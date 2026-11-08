//go:build linux && e2e

package mpv

import (
	"encoding/json"
	"errors"
	"os"
	"time"
)

// Test-only observations and fault injection at the real decode boundary.
func (d *Decoder) trace(event string, r decodeRequest) error {
	if path := os.Getenv("GOBOX_DECODER_TRACE"); path != "" {
		file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0600)
		if err != nil {
			return err
		}
		err = json.NewEncoder(file).Encode(struct {
			Event     string  `json:"event"`
			Path      string  `json:"path"`
			Second    float64 `json:"second"`
			Thumbnail bool    `json:"thumbnail"`
		}{event, r.path, r.second, r.thumbnail})
		closeErr := file.Close()
		if err != nil {
			return err
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if event != "start" {
		return nil
	}
	for gate := os.Getenv("GOBOX_DECODER_GATE"); gate != ""; {
		data, err := os.ReadFile(gate)
		if errors.Is(err, os.ErrNotExist) {
			break
		} else if err != nil {
			return err
		}
		if string(data) == "thumbnail" && !r.thumbnail {
			break
		}
		if err := d.interrupted(r); err != nil {
			return err
		}
		select {
		case <-time.After(5 * time.Millisecond):
		case <-r.ctx.Done():
			return r.ctx.Err()
		case <-d.stop:
			return ErrDecoderClosed
		}
	}
	if path := os.Getenv("GOBOX_DECODER_FAIL"); path != "" {
		if _, err := os.Stat(path); err == nil {
			return errors.New("injected decoder failure")
		} else if !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}
