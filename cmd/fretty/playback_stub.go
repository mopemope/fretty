//go:build !linux || !cgo

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/toneplan"
	"github.com/mopemope/fretty/internal/tui"
)

const setupCGO = false

func waitSetupByte(*os.File) error { return errSetupCanceled }

func playback(config.Config, io.Writer, bool, string, *dsp.Mono) error {
	return errors.New("Audio unavailable. On Linux with cgo and a C compiler, run make build-audio")
}

func playRecording(string, string, io.Writer) error {
	return errors.New("Audio unavailable. On Linux with cgo and a C compiler, run make build-audio")
}

func compareTakes(cfg config.Config, out io.Writer) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	return tui.RunTakes(ctx, os.Stdin, out, cfg, func(toneplan.Reamp, tui.TakeOptions) error {
		return errors.New("Playback needs Linux + cgo. Run make build-audio")
	})
}
