//go:build unix

package dsp

import (
	"os"

	"golang.org/x/sys/unix"
)

func openAssetFile(path string) (*os.File, error) {
	// The path can change after Stat. Do not wait on an unexpected FIFO.
	return os.OpenFile(path, os.O_RDONLY|unix.O_NONBLOCK, 0)
}
