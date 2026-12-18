//go:build !linux || !cgo

package main

import (
	"errors"
	"io"

	"github.com/mopemope/fretty.go/internal/config"
)

const setupCGO = false

func playback(config.Config, io.Writer, bool, string) error {
	return errors.New("Audio unavailable. On Linux with cgo and a C compiler, run make build-audio")
}
