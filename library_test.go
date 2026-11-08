package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLibraryPersistence(t *testing.T) {
	dir := t.TempDir()
	video := filepath.Join(dir, "电影.MKV")
	if err := os.WriteFile(video, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "ignore.txt"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(dir, filepath.Join(dir, "loop")); err != nil {
		t.Fatal(err)
	}
	items, err := discover([]string{dir, video})
	if err != nil || len(items) != 1 {
		t.Fatalf("discover: %v, %v", items, err)
	}
	stateFile := filepath.Join(t.TempDir(), "library.json")
	lib, err := loadLibrary(stateFile)
	if err != nil {
		t.Fatal(err)
	}
	lib.merge(items)
	lib.merge(items)
	if len(lib.Items) != 1 {
		t.Fatal("duplicate import")
	}
	lib.Items[0].Position, lib.Items[0].Duration, lib.Items[0].Favorite = 32, 120, true
	if err := lib.save(); err != nil {
		t.Fatal(err)
	}
	reloaded, err := loadLibrary(stateFile)
	if err != nil || len(reloaded.Items) != 1 || reloaded.Items[0].Position != 32 || !reloaded.Items[0].Favorite {
		t.Fatalf("round trip: %+v %v", reloaded, err)
	}
	if err := os.WriteFile(stateFile, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := loadLibrary(stateFile); err == nil {
		t.Fatal("silently accepted corrupt state")
	}
	data, _ := os.ReadFile(stateFile)
	if string(data) != "broken" {
		t.Fatal("corrupt state was overwritten")
	}
	if _, err := discover([]string{filepath.Join(dir, "missing")}); err == nil {
		t.Fatal("missing path accepted")
	}
}
