//go:build !purego

package wavenet

import "golang.org/x/sys/cpu"

func init() {
	if cpu.X86.HasAVX2 {
		mac2 = mac2AVX2
		activate = activateAVX2
	}
}

//go:noescape
func mac2AVX2(dst *[2]*row, inputs []*row, weights [][2]float32, bias *[2]float32, frames int, residual bool)

//go:noescape
func activateAVX2(hidden, sum []row, frames int)
