package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestRoomReference(t *testing.T) {
	// Compare with the original time-domain FIR, including multiple ring
	// wraps and the tail after the input ends. Allow float32 rounding.
	for _, n := range []int{1, 127, 128, 129, 255, 256, 257, 4099} {
		taps := make([]float32, n)
		for i := range taps {
			taps[i] = float32(math.Sin(.19*float64(i)) * .001)
		}
		src := make([]float32, n*4+512)
		for i := range 3 * n {
			src[i] = float32(math.Cos(.61 * float64(i)))
		}
		want := slices.Clone(src)
		newFIR(taps).process(want)
		got := slices.Clone(src)
		f := newRoom(taps)
		for i := 0; i < len(got); {
			end := min(i+1+i%512, len(got))
			f.process(got[i:end])
			i = end
		}
		for i, v := range got {
			if !(math.Abs(float64(v-want[i])) < 1e-6) {
				t.Fatal(n, i, v, want[i])
			}
		}
		all := slices.Clone(src)
		newRoom(taps).process(all)
		if !slices.Equal(all, got) {
			t.Fatal("split", n)
		}
		f.process(src[:131])
		f.reset()
		clear(src)
		f.process(src)
		for _, x := range src {
			if x != 0 {
				t.Fatal("reset", x)
			}
		}
	}
}

// A bypass can discard a half-computed hop. Exercise both parities of
// the partition count and the gradual refill of the invalidated ring.
func TestRoomResetMidHop(t *testing.T) {
	for _, partitions := range []int{4, 5} {
		taps := make([]float32, partitions*hop+1)
		for i := range taps {
			taps[i] = float32(math.Cos(.23*float64(i)) * .01)
		}
		f := newRoom(taps)
		before := make([]float32, 2*partitions*hop+hop/2)
		for i := range before {
			before[i] = .5
		}
		f.process(before)
		f.reset()

		got := make([]float32, 3*len(taps))
		for i := range len(taps) {
			got[i] = float32(math.Sin(.11 * float64(i)))
		}
		want := slices.Clone(got)
		newFIR(taps).process(want)
		f.process(got)
		for i, v := range got {
			if !(math.Abs(float64(v-want[i])) < 1e-6) {
				t.Fatal(partitions, i, v, want[i])
			}
		}
	}
}
