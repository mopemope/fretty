//go:build !unix

package dsp

import "os"

func openAssetFile(path string) (*os.File, error) {
	return os.Open(path)
}
