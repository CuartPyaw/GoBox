package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

type Media struct {
	Path       string    `json:"path"`
	Title      string    `json:"title"`
	Size       int64     `json:"size"`
	Modified   time.Time `json:"modified"`
	Position   float64   `json:"position"`
	Duration   float64   `json:"duration"`
	LastPlayed time.Time `json:"lastPlayed,omitempty"`
	Favorite   bool      `json:"favorite,omitempty"`
}

type Library struct {
	Items  []Media `json:"items"`
	Volume float64 `json:"volume"`
	file   string
}

var videoExtensions = []string{"mp4", "mkv", "mov", "webm", "avi", "m4v", "wmv", "flv", "ts", "m2ts", "mts", "mpg", "mpeg", "ogv", "vob", "3gp"}

func isVideo(path string) bool {
	return slices.Contains(videoExtensions, strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), "."))
}

// discover follows explicit input paths, but never follows directory symlinks.
func discover(paths []string) ([]Media, error) {
	var items []Media
	seen := make(map[string]bool)
	add := func(path string, info fs.FileInfo) {
		if !info.Mode().IsRegular() || !isVideo(path) || seen[path] {
			return
		}
		seen[path] = true
		items = append(items, Media{Path: path, Title: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Size: info.Size(), Modified: info.ModTime()})
	}
	for _, path := range paths {
		absolute, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		absolute, err = filepath.EvalSymlinks(absolute)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(absolute)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			add(absolute, info)
			continue
		}
		err = filepath.WalkDir(absolute, func(path string, entry fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !isVideo(path) {
				return nil
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			add(path, info)
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return items, nil
}

func loadLibrary(path string) (*Library, error) {
	lib := &Library{Volume: 80, file: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return lib, nil
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(data, lib); err != nil {
		return nil, fmt.Errorf("媒体库无法读取，已保留原文件 %s：%w", path, err)
	}
	return lib, nil
}

func (lib *Library) merge(items []Media) {
	known := make(map[string]int, len(lib.Items))
	for i, item := range lib.Items {
		known[item.Path] = i
	}
	for _, item := range items {
		if i, ok := known[item.Path]; ok {
			lib.Items[i].Size, lib.Items[i].Modified = item.Size, item.Modified
		} else {
			known[item.Path] = len(lib.Items)
			lib.Items = append(lib.Items, item)
		}
	}
}

// save never replaces existing state until a complete new file is on disk.
func (lib *Library) save() error {
	data, err := json.MarshalIndent(lib, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(lib.file), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(lib.file), ".library-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	if _, err = file.Write(data); err == nil {
		err = file.Sync()
	}
	closeErr := file.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), lib.file)
}

func (lib *Library) find(path string) *Media {
	for i := range lib.Items {
		if lib.Items[i].Path == path {
			return &lib.Items[i]
		}
	}
	return nil
}

func clock(seconds float64) string {
	n := max(0, int(seconds))
	if n >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", n/3600, n/60%60, n%60)
	}
	return fmt.Sprintf("%02d:%02d", n/60, n%60)
}
