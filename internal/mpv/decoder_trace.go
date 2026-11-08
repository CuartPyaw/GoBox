//go:build linux && !e2e

package mpv

func (d *Decoder) trace(_ string, _ decodeRequest) error { return nil }
