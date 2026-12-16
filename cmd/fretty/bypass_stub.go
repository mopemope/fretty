//go:build !linux || !cgo

package main

import (
	"errors"
	"io"

	"github.com/mopemope/fretty.go/internal/config"
)

func bypass(config.Audio, io.Writer) error {
	return errors.New("bypass には Linux と CGO_ENABLED=1 でのビルドが必要です（make build-audio）")
}
