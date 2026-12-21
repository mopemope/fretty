//go:build !unix

package library

import "os"

func openScanDir(path string) (*os.File, error) {
	return os.Open(path)
}
