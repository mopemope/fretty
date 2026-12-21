//go:build unix

package library

import (
	"os"

	"golang.org/x/sys/unix"
)

// Check the opened object is a directory at open time; do not follow a
// replaced final path component or block opening a non-directory.
func openScanDir(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW, 0)
}
