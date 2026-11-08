package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image/jpeg"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"gobox/internal/mpv"
)

type application struct {
	win                                                   *mygo.Window
	player                                                *mpv.Player
	decoder                                               *mpv.Decoder
	library                                               *Library
	dataDir                                               string
	page, query, current, message                         string
	queue                                                 []string
	queueVisible, fullscreen, busy, repeat, tracksVisible bool
	bitmap                                                *ui.Bitmap
	preview                                               seekPreview
	thumbs                                                map[string]*ui.Bitmap
	pending                                               map[string]bool
	thumbSlots                                            chan struct{}
	lastSave                                              time.Time
	ended                                                 bool
}

func (a *application) report(err error) {
	if err != nil {
		a.message = err.Error()
	}
}

func (a *application) saveProgress() {
	if item := a.library.find(a.current); item != nil && a.player.State.Loaded {
		item.Position, item.Duration = a.player.State.Position, a.player.State.Duration
		if a.player.State.Ended {
			item.Position = 0
		}
	}
	a.library.Volume = a.player.State.Volume
}

func (a *application) save() {
	a.saveProgress()
	a.report(a.library.save())
	a.lastSave = time.Now()
}

func (a *application) play(path string) {
	a.saveProgress()
	item := a.library.find(path)
	if item == nil {
		return
	}
	position := item.Position
	if item.Duration > 0 && position >= item.Duration-3 {
		position = 0
	}
	if err := a.player.Open(path, position); err != nil {
		a.report(err)
		return
	}
	a.preview.reset()
	a.current, a.page, a.bitmap, a.ended = path, "正在播放", nil, false
	item.LastPlayed = time.Now()
	if !slices.Contains(a.queue, path) {
		a.queue = append(a.queue, path)
	}
	a.message = ""
	a.win.SetTitle(item.Title + " — GoBox")
	a.report(a.library.save())
}

func (a *application) togglePlay() {
	if a.current == "" {
		return
	}
	if a.player.State.Ended {
		a.report(a.player.Seek(0))
		a.ended = false
		a.report(a.player.Set("pause", "no"))
	} else {
		a.report(a.player.Command("cycle", "pause"))
	}
}

func (a *application) next(delta int) {
	index := slices.Index(a.queue, a.current)
	if index < 0 || len(a.queue) == 0 {
		return
	}
	target := index + delta
	if a.repeat {
		target = (target + len(a.queue)) % len(a.queue)
	}
	if target >= 0 && target < len(a.queue) {
		a.play(a.queue[target])
	}
}

func (a *application) toggleFullscreen() {
	a.fullscreen = !a.fullscreen
	if a.fullscreen {
		a.page = "正在播放"
	}
	a.win.SetFullScreen(a.fullscreen)
}

func (a *application) setVolume(value float64) {
	value = max(0, min(value, 100))
	if err := a.player.Set("volume", strconv.FormatFloat(value, 'f', -1, 64)); err != nil {
		a.report(err)
		return
	}
	a.player.State.Volume = value
}

func (a *application) pick(directory bool) {
	if a.busy {
		return
	}
	go func() {
		opts := mygo.OpenDialogOptions{Parent: a.win, Title: "打开视频", Multiple: !directory, Directory: directory}
		if !directory {
			opts.Filters = []mygo.FileFilter{{Name: "视频文件", Extensions: videoExtensions}, {Name: "所有文件", Extensions: []string{"*"}}}
		}
		paths, err := mygo.Dialog.Open(opts)
		a.win.Update(func() {
			a.report(err)
			if len(paths) > 0 {
				a.importPaths(paths, !directory)
			}
		})
	}()
}

func (a *application) importPaths(paths []string, play bool) {
	if a.busy {
		a.message = "正在导入，请稍候"
		return
	}
	a.busy = true
	go func() {
		items, err := discover(paths)
		a.win.Update(func() {
			a.busy = false
			if err != nil {
				a.report(err)
				return
			}
			if len(items) == 0 {
				a.message = "没有找到支持的视频文件"
				return
			}
			a.library.merge(items)
			a.report(a.library.save())
			if play {
				a.queue = nil
				for _, item := range items {
					a.queue = append(a.queue, item.Path)
				}
				a.play(items[0].Path)
			} else {
				a.page = "视频库"
				a.message = fmt.Sprintf("已导入 %d 个视频", len(items))
			}
		})
	}()
}

func (a *application) pickSubtitle() {
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: a.win, Title: "添加字幕", Filters: []mygo.FileFilter{{Name: "字幕", Extensions: []string{"srt", "ass", "ssa", "vtt", "sub"}}}})
		a.win.Update(func() {
			a.report(err)
			if len(paths) > 0 {
				a.report(a.player.AddSubtitle(paths[0]))
			}
		})
	}()
}

func (a *application) snapshot() {
	go func() {
		path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: a.win, Title: "保存视频截图", DefaultPath: "GoBox-" + time.Now().Format("20060102-150405") + ".png", Filters: []mygo.FileFilter{{Name: "PNG", Extensions: []string{"png"}}}})
		a.win.Update(func() {
			a.report(err)
			if path != "" {
				if err := a.player.Command("screenshot-to-file", path, "subtitles"); err != nil {
					a.report(err)
				} else {
					a.message = "截图已保存：" + path
				}
			}
		})
	}()
}

func (a *application) pump(c *ui.Context) {
	if a.current == "" {
		return
	}
	if err := a.player.Poll(); err != nil {
		a.message = err.Error()
	}
	s := a.player.State
	a.saveProgress()
	if a.page == "正在播放" && s.Width > 0 && s.Height > 0 {
		width := min(s.Width, 1280)
		height := max(16, width*s.Height/s.Width)
		if height > 720 {
			width = max(16, width*720/height)
			height = 720
		}
		frame, err := a.player.Frame(width, height)
		a.report(err)
		if frame != nil {
			if a.bitmap == nil {
				a.bitmap = ui.NewBitmap(frame)
			} else {
				a.bitmap.Update(frame)
			}
		}
	}
	if s.Ended && !a.ended {
		a.ended = true
		a.save()
		a.next(1)
	}
	if time.Since(a.lastSave) >= 5*time.Second && s.Loaded {
		a.save()
	}
	if s.Loaded && !s.Paused && !s.Ended {
		c.After(time.Second / 60)
	} else {
		c.After(100 * time.Millisecond)
	}
}

func (a *application) thumbnail(item Media) *ui.Bitmap {
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(item.Path+item.Modified.String())))
	if bitmap := a.thumbs[key]; bitmap != nil {
		return bitmap
	}
	if a.pending[key] {
		return nil
	}
	select {
	case a.thumbSlots <- struct{}{}:
	default:
		return nil
	}
	a.pending[key] = true
	go func() {
		defer func() { <-a.thumbSlots }()
		path := filepath.Join(a.dataDir, "thumbnails", key+".jpg")
		data, err := os.ReadFile(path)
		if err != nil {
			if err = os.MkdirAll(filepath.Dir(path), 0700); err == nil {
				ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
				defer cancel()
				frame, decodeErr := a.decoder.Thumbnail(ctx, item.Path)
				err = decodeErr
				if err == nil {
					var encoded bytes.Buffer
					if err = jpeg.Encode(&encoded, frame, &jpeg.Options{Quality: 85}); err == nil {
						data = encoded.Bytes()
						err = os.WriteFile(path, data, 0600)
					}
				}
			}
		}
		a.win.Update(func() {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				delete(a.pending, key)
			}
			if err == nil {
				if bitmap, e := ui.DecodeBitmap(data); e == nil {
					a.thumbs[key] = bitmap
				}
			}
		})
	}()
	return nil
}
