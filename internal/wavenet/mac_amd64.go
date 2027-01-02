//go:build !purego

package wavenet

import "golang.org/x/sys/cpu"

func init() {
	if cpu.X86.HasAVX2 {
		mac2 = mac2AVX2
		activate = activateAVX2
		if !fusedDot(1+0x1p-23, 1-0x1p-23) {
			leakyReLU = leakyReLUAVX2
			if cpu.X86.HasAVX512 && cpu.X86.HasAVX512F {
				wideA2 = macA2AVX512
			}
		}
	}
}

// Probe the same float32 accumulation as the pinned Go dot product.
// The product rounds to 1 before adding -1, but a fused operation keeps
// the -2^-46 remainder. Build tags alone can disagree with code generation.
//
//go:noinline
func fusedDot(a, b float32) bool {
	sum := float32(-1)
	sum += a * b
	return sum != 0
}

//go:noescape
func mac2AVX2(dst []*row, inputs []*row, weights [][2]float32, bias []float32, frames int, residual bool)

//go:noescape
func activateAVX2(hidden, sum []row, frames int)

//go:noescape
func leakyReLUAVX2(hidden, sum []row, frames int)

//go:noescape
func macA2AVX512(dst []*row, inputs []*row, weights [][2]float32, bias []float32, frames int, residual bool)
