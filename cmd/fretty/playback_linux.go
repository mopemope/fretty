//go:build cgo

package main

import (
	"context"
	"errors"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/charmbracelet/x/term"

	"github.com/mopemope/fretty.go/internal/audio"
	"github.com/mopemope/fretty.go/internal/config"
)

const setupCGO = true

func playback(cfg config.Config, w io.Writer, interactive bool, diagnostics string) error {
	if interactive {
		out, ok := w.(*os.File)
		if !ok || !term.IsTerminal(out.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
			return errors.New("tui requires a terminal on stdin and stdout")
		}
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return audio.Run(ctx, cfg, os.Stdin, w, interactive, diagnostics)
}
