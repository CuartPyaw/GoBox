package main

import (
	"context"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
)

type previewFrame struct {
	second int
	bitmap *ui.Bitmap
}

type seekPreview struct {
	cachePath string
	cacheInfo os.FileInfo
	cache     []previewFrame

	path   string
	second int
	since  time.Time
	cancel context.CancelFunc
	bitmap *ui.Bitmap
	failed bool
}

func (p *seekPreview) clear() {
	if p.cancel != nil {
		p.cancel()
	}
	*p = seekPreview{cachePath: p.cachePath, cacheInfo: p.cacheInfo, cache: p.cache}
}

func (p *seekPreview) reset() {
	p.clear()
	*p = seekPreview{}
}

func (a *application) previewAt(c *ui.Context, second int) {
	p := &a.preview
	if p.path == "" {
		info, err := os.Stat(a.current)
		if err != nil || p.cachePath != a.current || p.cacheInfo == nil || !os.SameFile(p.cacheInfo, info) || p.cacheInfo.Size() != info.Size() || !p.cacheInfo.ModTime().Equal(info.ModTime()) {
			p.cache = nil
		}
		p.cachePath, p.cacheInfo = a.current, info
	}
	if p.path != a.current || p.second != second {
		p.clear()
		p.path, p.second, p.since = a.current, second, time.Now()
		for _, frame := range p.cache {
			if frame.second == second {
				p.bitmap = frame.bitmap
				break
			}
		}
	}
	if p.bitmap != nil || p.cancel != nil {
		return
	}
	if remaining := 40*time.Millisecond - time.Since(p.since); remaining > 0 {
		c.After(remaining)
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	p.cancel = cancel
	path := p.path
	go func() {
		work, stop := context.WithTimeout(ctx, 8*time.Second)
		defer stop()
		frame, err := a.decoder.Preview(work, path, float64(second))
		a.win.Update(func() {
			// A cancelled request must not replace a newer time or video's preview.
			if ctx.Err() != nil {
				return
			}
			if err == nil {
				p.bitmap = ui.NewBitmap(frame)
			}
			p.failed = err != nil
			if !p.failed {
				if len(p.cache) == 32 {
					copy(p.cache, p.cache[1:])
					p.cache = p.cache[:31]
				}
				p.cache = append(p.cache, previewFrame{second: second, bitmap: p.bitmap})
			}
		})
	}()
}

func (a *application) showSeekPreview(c *ui.Context, slider ui.Element) {
	x, _, over := slider.PointerPosition()
	r := slider.Bounds()
	s := a.player.State
	inset := c.Theme().Space(2.5)
	if !over || !s.Loaded || s.Duration <= 0 || r.W <= 2*inset {
		a.preview.clear()
		return
	}
	fraction := max(0, min(1, float64((x-inset)/(r.W-2*inset))))
	// Sample once per second; the last whole second avoids seeking past the video into an audio tail.
	second := min(int(fraction*s.Duration), max(0, int(s.Duration)-1))
	a.previewAt(c, second)
	width, _ := c.Size()
	left := max(8, min(r.X+x-112, width-232))
	ui.Overlay(c, func() {
		ui.Column(c).Absolute().Left(left).Top(max(8, r.Y-164)).Width(224).
			Padding(8).Gap(6).Background(surface).Border(1, border).Radius(8).PassThrough().Children(func() {
			ui.Box(c).Size(206, 116).Background(background).Center().Clip().Children(func() {
				if a.preview.bitmap != nil {
					ui.Image(c, a.preview.bitmap).Size(206, 116).Fit(ui.Contain).Label("进度预览画面")
				} else {
					text := "正在生成预览…"
					if a.preview.failed {
						text = "预览不可用"
					}
					ui.Text(c, text).FontSize(11).TextColor(muted)
				}
			})
			ui.Text(c, clock(float64(second))).Label("预览时间 " + clock(float64(second))).FontSize(11).TextColor(accent).AlignSelf(ui.Center)
		})
	})
}
