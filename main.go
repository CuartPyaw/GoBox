//go:build linux

package main

import (
	"flag"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"gobox/internal/mpv"
)

func main() {
	// Let GTK file dialogs use the desktop's default portal (e.g. Strata).
	if _, set := os.LookupEnv("GTK_USE_PORTAL"); !set {
		if err := os.Setenv("GTK_USE_PORTAL", "1"); err != nil {
			log.Fatal(err)
		}
	}
	// GTK initializes the C locale; libmpv requires decimal points in LC_NUMERIC.
	if err := os.Setenv("LC_NUMERIC", "C"); err != nil {
		log.Fatal(err)
	}
	base := os.Getenv("XDG_DATA_HOME")
	if base == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			log.Fatal(err)
		}
		base = filepath.Join(home, ".local", "share")
	}
	dataDir := flag.String("data-dir", filepath.Join(base, "gobox"), "媒体库和缩略图保存目录")
	flag.Parse()
	lib, err := loadLibrary(filepath.Join(*dataDir, "library.json"))
	if err != nil {
		log.Fatal(err)
	}
	a := &application{library: lib, dataDir: *dataDir, page: "首页", queueVisible: true, thumbs: make(map[string]*ui.Bitmap), pending: make(map[string]bool), thumbSlots: make(chan struct{}, 2), lastSave: time.Now()}
	mygo.App.SetName("GoBox")
	mygo.App.WhenReady(func() {
		player, err := mpv.New(os.Getenv("GOBOX_TEST_SILENT") == "1")
		if err != nil {
			log.Print(err)
			go func() { mygo.Dialog.Error("GoBox 无法启动", err.Error()); mygo.App.Quit() }()
			return
		}
		a.player = player
		a.decoder = mpv.NewDecoder()
		a.setVolume(lib.Volume)
		a.win = mygo.NewWindow(mygo.WindowOptions{Title: "GoBox", Width: 1240, Height: 820, MinWidth: 900, MinHeight: 620, TitleBarStyle: mygo.TitleBarHidden, HideWindowButtons: true, Content: ui.View(a.view)})
		a.win.OnClose(func(_ *mygo.CloseEvent) { a.save() })
		a.win.OnClosed(func() { a.preview.reset(); a.decoder.Close(); player.Close() })
		a.win.OnEnterFullScreen(func() { a.fullscreen = true; a.win.Invalidate() })
		a.win.OnLeaveFullScreen(func() { a.fullscreen = false; a.win.Invalidate() })
		a.win.OnFileDrop(func(e *mygo.FileDropEvent) {
			if len(e.Paths) == 1 {
				ext := filepath.Ext(e.Paths[0])
				if ext == ".srt" || ext == ".ass" || ext == ".vtt" {
					a.report(player.AddSubtitle(e.Paths[0]))
					return
				}
			}
			a.importPaths(e.Paths, true)
		})
		if flag.NArg() > 0 {
			a.importPaths(flag.Args(), true)
		}
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
