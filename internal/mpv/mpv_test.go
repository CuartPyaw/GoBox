//go:build linux

package mpv

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

// Exercises the real shared library: decode, render, seek while paused, tracks,
// subtitle loading, EOF, missing media, and idempotent resource cleanup.
func TestPlayback(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	video := filepath.Join(dir, "a video 测试.mkv")
	cmd := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=24", "-f", "lavfi", "-i", "sine=frequency=440", "-t", "5", "-c:v", "mpeg4", "-c:a", "aac", video)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("fixture: %v: %s", err, out)
	}
	p, err := New(true)
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if err := p.Open("https://example.com/video.mp4", 0); err == nil {
		t.Fatal("accepted network URL")
	}
	if err := p.Open(filepath.Join(dir, "missing.mkv"), 0); err == nil {
		t.Fatal("accepted missing file")
	}
	if err := p.Open(video, 1); err != nil {
		t.Fatal(err)
	}
	wait := func(check func() bool) {
		t.Helper()
		deadline := time.Now().Add(8 * time.Second)
		for time.Now().Before(deadline) {
			if err := p.Poll(); err != nil {
				t.Fatal(err)
			}
			if check() {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("playback timed out: %+v", p.State)
	}
	var colored bool
	wait(func() bool {
		img, err := p.Frame(320, 180)
		if err != nil {
			t.Fatal(err)
		}
		if img != nil {
			for i := 0; i < len(img.Pix); i += 4 {
				if img.Pix[i] > 20 && img.Pix[i+1] > 20 {
					colored = true
					break
				}
			}
		}
		return colored && p.State.Duration > 4 && p.State.Position >= 1
	})
	if err := p.Set("pause", "yes"); err != nil {
		t.Fatal(err)
	}
	if err := p.Seek(2); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return p.State.Paused && p.State.Position > 1.8 && p.State.Position < 2.3 })
	if err := p.Set("volume", "37"); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("speed", "1.5"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return p.State.Volume == 37 && p.State.Speed == 1.5 })
	if len(p.State.Tracks) < 2 {
		t.Fatalf("missing tracks: %+v", p.State.Tracks)
	}
	sub := filepath.Join(dir, "sub 测试.srt")
	if err := os.WriteFile(sub, []byte("1\n00:00:00,000 --> 00:00:05,000\nGoBox subtitle\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.AddSubtitle(sub); err != nil {
		t.Fatal(err)
	}
	wait(func() bool {
		for _, tr := range p.State.Tracks {
			if tr.Type == "sub" && tr.Selected {
				return true
			}
		}
		return false
	})
	shot := filepath.Join(dir, "snapshot.png")
	if err := p.Command("screenshot-to-file", shot, "subtitles"); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(shot); err != nil || len(data) < 8 || string(data[:8]) != "\x89PNG\r\n\x1a\n" {
		t.Fatalf("invalid screenshot: %v", err)
	}
	if err := p.Seek(4.7); err != nil {
		t.Fatal(err)
	}
	if err := p.Set("pause", "no"); err != nil {
		t.Fatal(err)
	}
	wait(func() bool { return p.State.Ended })
	p.Close()
	p.Close()
}
