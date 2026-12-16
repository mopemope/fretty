//go:build !linux || !cgo

package main

import (
	"errors"
	"io"

	"github.com/mopemope/fretty.go/internal/config"
)

func playback(config.Config, io.Writer, bool) error {
	return errors.New("bypass / nam / tui には Linux と CGO_ENABLED=1 でのビルドが必要です（make build-audio）")
}
