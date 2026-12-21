//go:build !purego

package wavenet

import "golang.org/x/sys/cpu"

func init() {
	if cpu.X86.HasAVX2 {
		mac4 = mac4AVX2
		activate = activateAVX2
	}
}

//go:noescape
func mac4AVX2(dst *[4]row, inputs []*row, weights [][4]float32, bias *[4]float32, frames int, residual bool)

//go:noescape
func activateAVX2(hidden, sum []row, frames int)
