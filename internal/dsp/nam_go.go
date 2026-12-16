//go:build !linux || !cgo || !a2simd

package dsp

func tryA2(_ []byte, _ float64) (namProcessor, string) {
	return nil, ""
}
