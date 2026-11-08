//go:build linux

// Package mpv owns libmpv and its render contexts. Player is driven on one OS
// thread; Decoder manages its own controller and renderer threads.
package mpv

import (
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

type Track struct {
	ID                    int
	Type, Title, Language string
	Selected              bool
}

type State struct {
	Position, Duration, Volume, Speed float64
	Width, Height                     int
	Paused, Muted, Ended, Loaded      bool
	Title, Codec                      string
	Tracks                            []Track
}

type renderParam struct {
	Kind int32
	Data unsafe.Pointer
}
type event struct {
	ID, Error int32
	Userdata  uint64
	Data      unsafe.Pointer
}
type endEvent struct{ Reason, Error int32 }

type api struct {
	create          func() uintptr
	initialize      func(uintptr) int32
	setOption       func(uintptr, string, string) int32
	setProperty     func(uintptr, string, string) int32
	getProperty     func(uintptr, string, int32, unsafe.Pointer) int32
	getString       func(uintptr, string) unsafe.Pointer
	command         func(uintptr, unsafe.Pointer) int32
	waitEvent       func(uintptr, float64) *event
	free            func(unsafe.Pointer)
	destroy         func(uintptr)
	errorString     func(int32) string
	createRender    func(*uintptr, uintptr, unsafe.Pointer) int32
	updateRender    func(uintptr) uint64
	render          func(uintptr, unsafe.Pointer) int32
	freeRender      func(uintptr)
	setWakeup       func(uintptr, uintptr, uintptr)
	setRenderWakeup func(uintptr, uintptr, uintptr)
}

type Player struct {
	State                 State
	lib, handle, render   uintptr
	api                   api
	lastState, lastTracks time.Time
	buffers               [2]*image.RGBA
	buffer                int
}

// New uses the system libmpv. silent is for deterministic tests without audio hardware.
func New(silent bool) (*Player, error) {
	lib, err := purego.Dlopen("libmpv.so.2", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil, fmt.Errorf("无法加载 libmpv.so.2，请安装 mpv：%w", err)
	}
	p := &Player{lib: lib}
	for name, fn := range map[string]any{
		"mpv_create": &p.api.create, "mpv_initialize": &p.api.initialize,
		"mpv_set_option_string": &p.api.setOption, "mpv_set_property_string": &p.api.setProperty,
		"mpv_get_property": &p.api.getProperty, "mpv_get_property_string": &p.api.getString,
		"mpv_command": &p.api.command, "mpv_wait_event": &p.api.waitEvent,
		"mpv_free": &p.api.free, "mpv_terminate_destroy": &p.api.destroy,
		"mpv_error_string":          &p.api.errorString,
		"mpv_render_context_create": &p.api.createRender, "mpv_render_context_update": &p.api.updateRender,
		"mpv_render_context_render": &p.api.render, "mpv_render_context_free": &p.api.freeRender,
		"mpv_set_wakeup_callback":                &p.api.setWakeup,
		"mpv_render_context_set_update_callback": &p.api.setRenderWakeup,
	} {
		sym, e := purego.Dlsym(lib, name)
		if e != nil {
			p.Close()
			return nil, e
		}
		purego.RegisterFunc(fn, sym)
	}
	p.handle = p.api.create()
	if p.handle == 0 {
		p.Close()
		return nil, errors.New("mpv_create failed")
	}
	options := map[string]string{"vo": "libmpv", "idle": "yes", "keep-open": "yes", "terminal": "no", "config": "no", "input-default-bindings": "no", "osc": "no", "osd-level": "0", "volume": "80"}
	if silent {
		options["ao"] = "null"
	}
	for k, v := range options {
		if err := p.check(p.api.setOption(p.handle, k, v)); err != nil {
			p.Close()
			return nil, fmt.Errorf("MPV %s: %w", k, err)
		}
	}
	if err := p.check(p.api.initialize(p.handle)); err != nil {
		p.Close()
		return nil, err
	}
	sw := []byte("sw\x00")
	params := []renderParam{{1, unsafe.Pointer(&sw[0])}, {}}
	if err := p.check(p.api.createRender(&p.render, p.handle, unsafe.Pointer(&params[0]))); err != nil {
		p.Close()
		return nil, err
	}
	runtime.KeepAlive(sw)
	p.State.Volume, p.State.Speed = 80, 1
	return p, nil
}

func (p *Player) check(code int32) error {
	if code < 0 {
		return errors.New(p.api.errorString(code))
	}
	return nil
}

func localFile(path string) (string, error) {
	if strings.ContainsRune(path, 0) {
		return "", errors.New("文件路径包含空字符")
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("请选择本地文件")
	}
	return path, nil
}

func (p *Player) Open(path string, position float64) error {
	path, err := localFile(path)
	if err != nil {
		return err
	}
	if math.IsNaN(position) || math.IsInf(position, 0) || position < 0 {
		position = 0
	}
	if err := p.Command("loadfile", path, "replace", "-1", "start="+strconv.FormatFloat(position, 'f', 3, 64)); err != nil {
		return err
	}
	p.State = State{Volume: p.State.Volume, Speed: p.State.Speed}
	p.lastState, p.lastTracks = time.Time{}, time.Time{}
	return p.Set("pause", "no")
}

func (p *Player) Set(name, value string) error {
	if p.handle == 0 {
		return errors.New("播放器已关闭")
	}
	return p.check(p.api.setProperty(p.handle, name, value))
}

func (p *Player) Command(args ...string) error {
	if p.handle == 0 {
		return errors.New("播放器已关闭")
	}
	data := make([][]byte, len(args))
	ptrs := make([]*byte, len(args)+1)
	for i, arg := range args {
		if strings.ContainsRune(arg, 0) {
			return errors.New("MPV 参数包含空字符")
		}
		data[i] = append([]byte(arg), 0)
		ptrs[i] = &data[i][0]
	}
	err := p.check(p.api.command(p.handle, unsafe.Pointer(&ptrs[0])))
	runtime.KeepAlive(data)
	return err
}

func (p *Player) Seek(seconds float64) error {
	if math.IsNaN(seconds) || math.IsInf(seconds, 0) {
		return errors.New("无效的播放位置")
	}
	seconds = math.Max(0, math.Min(seconds, p.State.Duration))
	return p.Command("seek", strconv.FormatFloat(seconds, 'f', 3, 64), "absolute+exact")
}

func (p *Player) AddSubtitle(path string) error {
	path, err := localFile(path)
	if err != nil {
		return err
	}
	p.lastTracks = time.Time{}
	return p.Command("sub-add", path, "select")
}

func (p *Player) number(name string) float64 {
	var v float64
	p.api.getProperty(p.handle, name, 5, unsafe.Pointer(&v))
	return v
}
func (p *Player) flag(name string) bool {
	var v int32
	p.api.getProperty(p.handle, name, 3, unsafe.Pointer(&v))
	return v != 0
}
func (p *Player) text(name string) string {
	ptr := p.api.getString(p.handle, name)
	if ptr == nil {
		return ""
	}
	defer p.api.free(ptr)
	var b []byte
	for i := uintptr(0); ; i++ {
		v := *(*byte)(unsafe.Add(ptr, i))
		if v == 0 {
			break
		}
		b = append(b, v)
	}
	return string(b)
}

// Poll drains MPV events and takes an authoritative snapshot of playback state.
func (p *Player) Poll() error {
	if p.handle == 0 {
		return errors.New("播放器已关闭")
	}
	for range 128 {
		e := p.api.waitEvent(p.handle, 0)
		if e == nil || e.ID == 0 {
			break
		}
		switch e.ID {
		case 8:
			p.State.Loaded = true
			p.lastState, p.lastTracks = time.Time{}, time.Time{}
		case 7:
			if e.Data != nil {
				end := *(*endEvent)(e.Data)
				if end.Reason == 4 {
					p.State.Loaded = false
					return fmt.Errorf("无法播放：%s", p.api.errorString(end.Error))
				}
			}
		}
	}
	if time.Since(p.lastState) >= 100*time.Millisecond {
		p.lastState = time.Now()
		p.State.Position, p.State.Duration = p.number("time-pos"), p.number("duration")
		p.State.Paused, p.State.Muted, p.State.Ended = p.flag("pause"), p.flag("mute"), p.flag("eof-reached")
		p.State.Volume, p.State.Speed = p.number("volume"), p.number("speed")
		p.State.Width, p.State.Height = int(p.number("dwidth")), int(p.number("dheight"))
	}
	if p.State.Loaded && time.Since(p.lastTracks) >= time.Second {
		p.lastTracks = time.Now()
		p.State.Title, p.State.Codec = p.text("media-title"), p.text("video-codec")
		p.State.Tracks = nil
		for i, n := 0, min(int(p.number("track-list/count")), 128); i < n; i++ {
			prefix := fmt.Sprintf("track-list/%d/", i)
			p.State.Tracks = append(p.State.Tracks, Track{ID: int(p.number(prefix + "id")), Type: p.text(prefix + "type"), Title: p.text(prefix + "title"), Language: p.text(prefix + "lang"), Selected: p.flag(prefix + "selected")})
		}
	}
	return nil
}

// Frame returns a new frame only when MPV requests one, with two reusable buffers.
func (p *Player) Frame(width, height int) (*image.RGBA, error) {
	return p.frame(width, height, false)
}

func (p *Player) frame(width, height int, force bool) (*image.RGBA, error) {
	if p.render == 0 || !p.State.Loaded {
		return nil, nil
	}
	width, height = max(16, min(width, 1280)), max(16, min(height, 720))
	current := p.buffers[p.buffer]
	resize := current == nil || current.Rect.Dx() != width || current.Rect.Dy() != height
	if p.api.updateRender(p.render)&1 == 0 && !resize && !force {
		return nil, nil
	}
	p.buffer = 1 - p.buffer
	img := p.buffers[p.buffer]
	if img == nil || img.Rect.Dx() != width || img.Rect.Dy() != height {
		// shortcut: 720p CPU output until MyGo exposes a shared GPU texture API.
		stride := (width*4 + 63) &^ 63
		data := make([]byte, stride*height+63)
		offset := int((64 - uintptr(unsafe.Pointer(&data[0]))%64) % 64)
		img = &image.RGBA{Pix: data[offset : offset+stride*height], Stride: stride, Rect: image.Rect(0, 0, width, height)}
		p.buffers[p.buffer] = img
	}
	size := [2]int32{int32(width), int32(height)}
	format := []byte("rgb0\x00")
	stride := uintptr(img.Stride)
	params := []renderParam{{17, unsafe.Pointer(&size[0])}, {18, unsafe.Pointer(&format[0])}, {19, unsafe.Pointer(&stride)}, {20, unsafe.Pointer(&img.Pix[0])}, {}}
	err := p.check(p.api.render(p.render, unsafe.Pointer(&params[0])))
	runtime.KeepAlive(params)
	runtime.KeepAlive(format)
	runtime.KeepAlive(img)
	if err != nil {
		return nil, err
	}
	for y := range height {
		for x := range width {
			img.Pix[y*img.Stride+x*4+3] = 255
		}
	}
	return img, nil
}

func (p *Player) Close() {
	if p.render != 0 {
		p.api.freeRender(p.render)
		p.render = 0
	}
	if p.handle != 0 {
		p.api.destroy(p.handle)
		p.handle = 0
	}
	if p.lib != 0 {
		purego.Dlclose(p.lib)
		p.lib = 0
	}
}
