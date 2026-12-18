//go:build !linux || !cgo

package main

import (
	"errors"
	"io"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

const setupCGO = false

func playback(config.Config, io.Writer, bool, string, *dsp.Mono) error {
	return errors.New("Audio unavailable. On Linux with cgo and a C compiler, run make build-audio")
}

func playRecording(string, string, io.Writer) error {
	return errors.New("Audio unavailable. On Linux with cgo and a C compiler, run make build-audio")
}
