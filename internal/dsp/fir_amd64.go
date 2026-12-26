//go:build !purego

package dsp

import "golang.org/x/sys/cpu"

func init() {
	if cpu.X86.HasAVX2 {
		dot16 = dot16AVX2
		addSpectrum = addSpectrumAVX2
	}
}

//go:noescape
func dot16AVX2(sum *firSums, taps, history []float32)

//go:noescape
func addSpectrumAVX2(sum, a, b []complex128)
