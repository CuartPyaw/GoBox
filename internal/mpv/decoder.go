//go:build linux

package mpv

import (
	"context"
	"errors"
	"image"
	"math"
	"os"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ebitengine/purego"
)

var ErrDecoderClosed = errors.New("缩略图解码器已关闭")
var errPreviewPending = errors.New("等待优先处理预览")

// One permanent callback thunk; C retains integer cookies, never Go pointers.
var decoderWakeups sync.Map
var decoderCookie atomic.Uint64
var decoderCallbackOnce sync.Once
var decoderCallback uintptr

func registerDecoderWakeup(wake chan struct{}) uintptr {
	decoderCallbackOnce.Do(func() {
		decoderCallback = purego.NewCallback(func(cookie uintptr) {
			if value, ok := decoderWakeups.Load(cookie); ok {
				select {
				case value.(chan struct{}) <- struct{}{}:
				default:
				}
			}
		})
	})
	cookie := uintptr(decoderCookie.Add(1))
	decoderWakeups.Store(cookie, wake)
	return cookie
}

type decodeResult struct {
	image *image.RGBA
	err   error
}

type decodeRequest struct {
	ctx       context.Context
	path      string
	second    float64
	thumbnail bool
	reply     chan decodeResult
}

type decoderRenderRequest struct {
	width, height int
	reply         chan decodeResult
}

// Decoder owns one lazy, silent MPV instance. Preview requests preempt library
// work; only its controller touches client APIs, and only its renderer draws.
// Returned images are owned by the caller and remain unchanged by later jobs.
type Decoder struct {
	preview, thumbnails chan decodeRequest
	wake, stop, done    chan struct{}
	closeOnce           sync.Once

	player     *Player
	render     chan decoderRenderRequest
	stopRender func()
	cookie     uintptr
	path       string
	info       os.FileInfo
}

func NewDecoder() *Decoder {
	d := &Decoder{preview: make(chan decodeRequest, 1), thumbnails: make(chan decodeRequest, 2), wake: make(chan struct{}, 1), stop: make(chan struct{}), done: make(chan struct{})}
	go d.run()
	return d
}

func (d *Decoder) Preview(ctx context.Context, path string, second float64) (*image.RGBA, error) {
	return d.get(ctx, path, second, false)
}

func (d *Decoder) Thumbnail(ctx context.Context, path string) (*image.RGBA, error) {
	return d.get(ctx, path, 0, true)
}

func (d *Decoder) get(ctx context.Context, path string, second float64, thumbnail bool) (*image.RGBA, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if math.IsNaN(second) || math.IsInf(second, 0) || second < 0 {
		return nil, errors.New("无效的预览时间")
	}
	r := decodeRequest{ctx: ctx, path: path, second: second, thumbnail: thumbnail, reply: make(chan decodeResult, 1)}
	queue := d.preview
	if thumbnail {
		queue = d.thumbnails
	}
	select {
	case <-d.stop:
		return nil, ErrDecoderClosed
	default:
	}
	select {
	case queue <- r:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-d.stop:
		return nil, ErrDecoderClosed
	}
	select {
	case d.wake <- struct{}{}:
	default:
	}
	select {
	case result := <-r.reply:
		return result.image, result.err
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-d.stop:
		return nil, ErrDecoderClosed
	}
}

func (d *Decoder) Close() {
	d.closeOnce.Do(func() { close(d.stop) })
	select {
	case <-d.done:
	case <-time.After(2 * time.Second):
		// shortcut: a wedged libmpv call can delay teardown; window close must not hang.
	}
}

func (d *Decoder) interrupted(r decodeRequest) error {
	select {
	case <-d.stop:
		return ErrDecoderClosed
	default:
	}
	if err := r.ctx.Err(); err != nil {
		return err
	}
	if r.thumbnail && len(d.preview) > 0 {
		return errPreviewPending
	}
	return nil
}

func (d *Decoder) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(d.done)
	defer d.release()
	var pending *decodeRequest
	for {
		select {
		case <-d.stop:
			return
		default:
		}
		var r decodeRequest
		select {
		case r = <-d.preview:
		default:
			if pending != nil {
				r, pending = *pending, nil
			} else {
				select {
				case <-d.stop:
					return
				case <-d.wake:
					if d.player != nil {
						for d.player.api.waitEvent(d.player.handle, 0).ID != 0 {
						}
					}
					continue
				case r = <-d.preview:
				case r = <-d.thumbnails:
				}
			}
		}
		var img *image.RGBA
		err := d.interrupted(r)
		if err == nil {
			r.path, err = localFile(r.path)
		}
		if err == nil && d.player == nil {
			err = d.initialize()
		}
		active := err == nil
		if active {
			img, err = d.decode(r)
		}
		if err != nil {
			if active {
				_ = d.player.Command("stop")
				d.path, d.info = "", nil
			}
			stage := "fail"
			if errors.Is(err, errPreviewPending) {
				stage = "preempt"
			} else if r.ctx.Err() != nil || errors.Is(err, ErrDecoderClosed) {
				stage = "cancel"
			}
			_ = d.trace(stage, r)
			if errors.Is(err, errPreviewPending) {
				pending = &r
				continue
			}
		} else {
			_ = d.trace("done", r)
		}
		r.reply <- decodeResult{image: img, err: err}
	}
}

func (d *Decoder) initialize() error {
	p, err := New(true)
	if err != nil {
		return err
	}
	d.player = p
	d.cookie = registerDecoderWakeup(d.wake)
	p.api.setWakeup(p.handle, decoderCallback, d.cookie)
	d.render, d.stopRender = startDecoderRenderer(p)
	for _, option := range [][2]string{{"aid", "no"}, {"sid", "no"}, {"sub-auto", "no"}, {"audio-file-auto", "no"}, {"resume-playback", "no"}, {"hwdec", "no"}, {"vd-lavc-threads", "1"}, {"video-timing-offset", "0"}} {
		if err = p.Set(option[0], option[1]); err != nil {
			d.release()
			return err
		}
	}
	_ = d.trace("ready", decodeRequest{})
	return nil
}

func (d *Decoder) release() {
	if d.player == nil {
		return
	}
	_ = d.player.Command("stop")
	d.player.api.setWakeup(d.player.handle, 0, 0)
	decoderWakeups.Delete(d.cookie)
	d.stopRender()
	d.player.Close()
	d.player = nil
	_ = d.trace("close", decodeRequest{})
}

func (d *Decoder) decode(r decodeRequest) (*image.RGBA, error) {
	if err := d.trace("start", r); err != nil {
		return nil, err
	}
	if err := d.interrupted(r); err != nil {
		return nil, err
	}
	info, err := os.Stat(r.path)
	if err != nil {
		return nil, err
	}
	p := d.player
	panscan := "0"
	width, height := 320, 180
	if r.thumbnail {
		panscan, width, height = "1", 480, 270
	}
	if err = p.Set("panscan", panscan); err != nil {
		return nil, err
	}
	for p.api.waitEvent(p.handle, 0).ID != 0 {
	}
	loaded := d.path == r.path && d.info != nil && os.SameFile(d.info, info) && d.info.Size() == info.Size() && d.info.ModTime().Equal(info.ModTime())
	if loaded {
		err = p.Command("seek", strconv.FormatFloat(r.second, 'f', 3, 64), "absolute+exact")
	} else {
		err = p.Open(r.path, r.second)
		if err == nil {
			err = p.Set("pause", "yes")
		}
	}
	if err != nil {
		return nil, err
	}
	ready := false
	for {
		if err = d.interrupted(r); err != nil {
			return nil, err
		}
		for range 128 {
			e := p.api.waitEvent(p.handle, 0)
			if e.ID == 0 {
				break
			}
			switch e.ID {
			case 8:
				loaded = true
				if p.text("vid") == "no" {
					return nil, errors.New("文件没有可解码的视频轨道")
				}
			case 21:
				if loaded {
					ready = true
				}
			case 7:
				if e.Data != nil {
					end := *(*endEvent)(e.Data)
					if end.Error < 0 {
						return nil, p.check(end.Error)
					}
					if end.Reason == 4 {
						return nil, errors.New("无法读取视频画面")
					}
				}
			}
		}
		if ready && !p.flag("seeking") {
			reply := make(chan decodeResult, 1)
			select {
			case d.render <- decoderRenderRequest{width: width, height: height, reply: reply}:
			case <-r.ctx.Done():
				return nil, r.ctx.Err()
			case <-d.stop:
				return nil, ErrDecoderClosed
			}
			select {
			case result := <-reply:
				if err = d.interrupted(r); err != nil {
					return nil, err
				}
				d.path, d.info = r.path, info
				return result.image, result.err
			case <-r.ctx.Done():
				return nil, r.ctx.Err()
			case <-d.stop:
				return nil, ErrDecoderClosed
			}
		}
		select {
		case <-d.wake:
		case <-r.ctx.Done():
			return nil, r.ctx.Err()
		case <-d.stop:
			return nil, ErrDecoderClosed
		}
	}
}

func startDecoderRenderer(p *Player) (chan decoderRenderRequest, func()) {
	requests := make(chan decoderRenderRequest)
	wake, stop, done := make(chan struct{}, 1), make(chan struct{}), make(chan struct{})
	renderer := *p
	renderer.State.Loaded = true
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(done)
		cookie := registerDecoderWakeup(wake)
		renderer.api.setRenderWakeup(renderer.render, decoderCallback, cookie)
		defer func() { renderer.api.setRenderWakeup(renderer.render, 0, 0); decoderWakeups.Delete(cookie) }()
		width, height := 16, 16
		for {
			select {
			case <-stop:
				return
			case <-wake:
				_, _ = renderer.frame(width, height, false)
			case request := <-requests:
				width, height = request.width, request.height
				img, err := renderer.frame(width, height, true)
				var owned *image.RGBA
				if img != nil {
					owned = image.NewRGBA(img.Rect)
					for y := range height {
						copy(owned.Pix[y*owned.Stride:], img.Pix[y*img.Stride:y*img.Stride+width*4])
					}
				}
				request.reply <- decodeResult{image: owned, err: err}
			}
		}
	}()
	return requests, func() { close(stop); <-done }
}
