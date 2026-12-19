//go:build !linux || !cgo || !a2simd

package dsp

// NAMBuild identifies the NAM implementation compiled into the binary.
const NAMBuild = "Go"

func tryA2(_ []byte, _ float64) (namProcessor, string) {
	return nil, ""
}
