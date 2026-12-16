//go:build cgo

package main

import (
	"context"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/mopemope/fretty.go/internal/audio"
	"github.com/mopemope/fretty.go/internal/config"
)

func playback(cfg config.Config, w io.Writer) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	return audio.Run(ctx, cfg, os.Stdin, w)
}
