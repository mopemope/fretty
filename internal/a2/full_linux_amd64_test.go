//go:build cgo && (a2bench || a2simd)

package a2

import (
	"math"
	"math/rand/v2"
	"testing"

	"golang.org/x/sys/cpu"
)

func TestFullVectorWidth(t *testing.T) {
	rng := rand.New(rand.NewPCG(42, 8))
	weights := make([]float32, 12146)
	for i := range weights {
		weights[i] = .12 * (2*rng.Float32() - 1)
	}
	weights[len(weights)-1] = .0125
	m := New(8, weights)
	if m == nil {
		t.Fatal("Full initialization failed")
	}
	defer m.Close()
	want := fullISA
	if fullISA == "avx2+fma" && cpu.X86.HasAVX512 && cpu.X86.HasAVX512F {
		want = "avx512f+fma"
	}
	if m.ISA() != want {
		t.Fatalf("got %s, want %s", m.ISA(), want)
	}
	t.Log("Full", m.ISA(), "baseline", fullISA)

	// Keep the reference on the upstream kernel, independent of block
	// length. Alternate kernels on the other stream without resetting it.
	ref := New(8, weights)
	if ref == nil {
		t.Fatal("reference initialization failed")
	}
	defer ref.Close()
	ref.wide = 0
	var buf, out [513]float32
	for n := 1; n <= len(buf); n++ {
		for i := range buf[:n] {
			buf[i] = 2*rng.Float32() - 1
		}
		ref.Process(buf[:n], out[:n])
		m.Process(buf[:n], buf[:n])
		for i, v := range buf[:n] {
			if !(math.Abs(float64(v)) <= math.MaxFloat32) || math.Float32bits(v) != math.Float32bits(out[i]) {
				t.Fatalf("block=%d sample=%d got %g want %g", n, i, v, out[i])
			}
		}
	}
}
