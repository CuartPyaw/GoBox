//go:build linux

package mpv

import (
	"context"
	"errors"
	"image"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// These tests exercise real MPV decoding: stale frames, reusable image ownership,
// aspect ratios, cancellation, concurrent callers, changed files and shutdown.
func TestDecoder(t *testing.T) {
	dir := t.TempDir()
	fixture := func(name, filter string, seconds string) string {
		t.Helper()
		path := filepath.Join(dir, name)
		cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", filter, "-t", seconds, "-c:v", "mpeg4", "-threads", "1", path)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("fixture: %v: %s", err, out)
		}
		return path
	}
	video := fixture("colors.mkv", "color=c=red:s=320x180:r=24,drawbox=color=lime:t=fill:enable='between(t,2,4)',drawbox=color=blue:t=fill:enable='gte(t,4)'", "6")
	portrait := fixture("portrait.mkv", "color=c=red:s=160x240:r=24,drawbox=y=75:w=iw:h=90:color=lime:t=fill", "1")
	blue := fixture("blue.mkv", "color=c=blue:s=320x180:r=24", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	d := NewDecoder()
	defer d.Close()
	pixel := func(img *image.RGBA, x, y, channel int) {
		t.Helper()
		c := img.RGBAAt(x, y)
		values := []int{int(c.R), int(c.G), int(c.B)}
		if values[channel] < 180 || values[channel] < values[(channel+1)%3]+80 || values[channel] < values[(channel+2)%3]+80 {
			t.Fatalf("wrong frame/color: %v at %d,%d, expected channel %d", c, x, y, channel)
		}
	}
	cancelled, stop := context.WithCancel(ctx)
	stop()
	if _, err := d.Preview(cancelled, video, 1); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled request: %v", err)
	}
	for _, path := range []string{dir, filepath.Join(dir, "missing.mkv"), "https://example.com/a.mp4"} {
		if _, err := d.Preview(ctx, path, 0); err == nil {
			t.Fatalf("accepted invalid local media: %s", path)
		}
	}
	var first *image.RGBA
	for _, sample := range []struct {
		second  float64
		channel int
	}{{1, 0}, {3, 1}, {5, 2}, {1, 0}, {5, 2}, {3, 1}} {
		img, err := d.Preview(ctx, video, sample.second)
		if err != nil {
			t.Fatalf("preview at %.1f: %v", sample.second, err)
		}
		if img.Bounds().Dx() != 320 || img.Bounds().Dy() != 180 {
			t.Fatalf("preview size: %v", img.Bounds())
		}
		pixel(img, 160, 90, sample.channel)
		if first == nil {
			first = img
		}
	}
	img, err := d.Preview(ctx, portrait, 0)
	if err != nil {
		t.Fatal(err)
	}
	pixel(img, 160, 90, 1)
	if c := img.RGBAAt(0, 90); c.R > 10 || c.G > 10 || c.B > 10 {
		t.Fatalf("portrait preview must contain, not crop: %v", c)
	}
	img, err = d.Thumbnail(ctx, portrait)
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds().Dx() != 480 || img.Bounds().Dy() != 270 {
		t.Fatalf("thumbnail size: %v", img.Bounds())
	}
	pixel(img, 240, 2, 1)
	pixel(img, 240, 267, 1)

	var jobs sync.WaitGroup
	for range 16 {
		jobs.Go(func() {
			frame, err := d.Thumbnail(ctx, video)
			if err != nil {
				t.Error(err)
				return
			}
			c := frame.RGBAAt(240, 135)
			if c.R < 180 || c.G > 80 || c.B > 80 {
				t.Errorf("stale concurrent thumbnail: %v", c)
			}
		})
	}
	img, err = d.Preview(ctx, video, 3)
	if err != nil {
		t.Fatal(err)
	}
	pixel(img, 160, 90, 1)
	jobs.Wait()
	pixel(first, 160, 90, 0)

	data, err := os.ReadFile(blue)
	if err != nil {
		t.Fatal(err)
	}
	replacement := filepath.Join(dir, "replacement.mkv")
	if err = os.WriteFile(replacement, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(replacement, video); err != nil {
		t.Fatal(err)
	}
	img, err = d.Preview(ctx, video, 0)
	if err != nil {
		t.Fatal(err)
	}
	pixel(img, 160, 90, 2)
	d.Close()
	d.Close()
	if _, err = d.Preview(ctx, video, 0); !errors.Is(err, ErrDecoderClosed) {
		t.Fatalf("closed decoder: %v", err)
	}
	idle := NewDecoder()
	idle.Close()
}

func TestDecoderRecoversAfterFailure(t *testing.T) {
	dir := t.TempDir()
	broken := filepath.Join(dir, "broken.mkv")
	if err := os.WriteFile(broken, []byte("not a video"), 0600); err != nil {
		t.Fatal(err)
	}
	valid := filepath.Join(dir, "valid.mkv")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "color=c=blue:s=320x180:r=24", "-t", "1", "-c:v", "mpeg4", "-threads", "1", valid)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, out)
	}
	d := NewDecoder()
	defer d.Close()
	short, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := d.Preview(short, broken, 0); err == nil {
		t.Fatal("invalid video succeeded")
	}
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	img, err := d.Preview(ctx, valid, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = d.Preview(ctx, broken, 0); err == nil || errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("invalid media must report a decode error: %v", err)
	}
	img, err = d.Preview(ctx, valid, 0)
	if err != nil {
		t.Fatal(err)
	}
	wide := filepath.Join(dir, "long-gop.mkv")
	cmd = exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=24", "-t", "4", "-c:v", "mpeg4", "-g", "96", "-threads", "1", wide)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, out)
	}
	deadline, expire := context.WithTimeout(ctx, time.Millisecond)
	defer expire()
	if _, err = d.Preview(deadline, wide, 3.5); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("in-flight decode deadline: %v", err)
	}
	img, err = d.Preview(ctx, valid, 0)
	if err != nil {
		t.Fatal(err)
	}
	if c := img.RGBAAt(160, 90); c.B < 180 || c.R > 80 || c.G > 80 {
		t.Fatalf("failed to recover: %v", c)
	}
}
