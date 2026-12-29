package dsp

import (
	"math"
	"math/bits"
	"slices"
	"testing"
)

func TestFFTOrder(t *testing.T) {
	for n := 2; n <= 2*maxLateHop; n *= 2 {
		x := make([]int, n)
		for i := range x {
			x[i] = i
		}
		for _, s := range fftSwaps[bits.TrailingZeros(uint(n))] {
			x[s.i], x[s.j] = x[s.j], x[s.i]
		}
		for i, got := range x {
			want := 0
			for k := n + i; k > 1; k >>= 1 {
				want = want*2 + k%2
			}
			if got != want {
				t.Fatal(n, i, got, want)
			}
		}
	}
}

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
		f := newPartitioned(taps)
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
		newPartitioned(taps).process(all)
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
		f := newPartitioned(taps)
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

// Output alone cannot detect moving all the work back to the FFT boundary.
// Put impulses on either side of the midpoint of a uniform tail.
func TestRoomHalfHopSchedule(t *testing.T) {
	taps := make([]float32, longRoom-1)
	mid := ((len(taps) - 1) / hop) / 2
	taps[(mid+1)*hop] = .25
	taps[(mid+2)*hop] = .5
	f := newPartitioned(taps)
	input := make([]float32, (mid+1)*hop)
	input[0], input[hop] = .5, 1
	f.process(input)

	var block [hop + 1]float32
	f.process(block[:hop/2-1])
	// The preceding hop left a different sum in the scratch buffer.
	if dc := f.tail.partial[0]; dc != .125 {
		t.Fatalf("previous partial sum: %v, want .125", dc)
	}
	f.process(block[hop/2-1 : hop/2])
	if dc := f.tail.partial[0]; dc != .25 {
		t.Fatalf("midpoint sum: %v, want .25", dc)
	}
	f.process(block[hop/2:])
	if block[hop] != .5 {
		t.Fatalf("merged output: %v, want .5", block[hop])
	}
}

// Compare the two hop sizes across wrap, partial final partitions, a
// mid-hop reset, and the complete tail of the longest supported room.
func TestRoomLatePartitions(t *testing.T) {
	for _, n := range []int{longRoom, longRoom + 1, maxRoomTaps} {
		taps := make([]float32, n)
		for i := range taps {
			taps[i] = float32(math.Sin(.19*float64(i)) * .001)
		}
		taps[lateHop-1], taps[lateHop], taps[n-1] = .3, -.2, .1
		f := newPartitioned(taps)
		if f.tail.late == nil {
			t.Fatal("missing late partitions")
		}
		x := make([]float32, 3*n+lateHop)
		for i := range 2 * n {
			x[i] = float32(math.Cos(.61 * float64(i)))
		}
		want := slices.Clone(x)
		partitionIR(taps, 0, 0).process(want)
		for run := range 2 {
			got := slices.Clone(x)
			if run == 1 {
				f.process([]float32{1, 1, 1})
				f.reset()
			}
			for i := 0; i < len(got); {
				end := min(i+1+i%517, len(got))
				f.process(got[i:end])
				i = end
			}
			for i, v := range got {
				if !(math.Abs(float64(v-want[i])) < 1e-6) {
					t.Fatal(n, run, i, v, want[i])
				}
			}
		}
	}
}

func TestRoomTightBudget(t *testing.T) {
	taps := make([]float32, longRoom+1)
	blocks := []Block{{Kind: "ir", Role: "room"}}
	cost := 2 * lateExtra(len(taps), lateHop)
	for _, budget := range []int{cost - 1, cost} {
		c := chain{stages: []stage{{ir: &fir{taps: taps}, second: &irChannel{ir: &fir{taps: taps}}}}}
		left := c.partitionIRs(blocks, budget)
		s := c.stages[0]
		if (s.ir.tail.late != nil) != (budget == cost) || (s.second.ir.tail.late != nil) != (budget == cost) || left != budget%cost {
			t.Fatal("stereo partition budget", budget, left)
		}
	}
}

// Completed large partitions should contribute throughout a hop. A
// correct waveform alone would miss an end-of-hop burst of work.
func TestRoomLateSchedule(t *testing.T) {
	taps := make([]float32, maxRoomTaps)
	for i := lateHop; i < len(taps); i += lateHop {
		taps[i] = 1
	}
	f := newPartitioned(taps)
	r := f.tail.late
	// An impulse in each prior input hop gives unit DC in every slot.
	for i := range r.count {
		r.history[i*len(r.partial)] = 1
	}
	var x [64]float32
	for end := len(x); end <= lateHop; end += len(x) {
		f.process(x[:])
		if got, want := real(r.partial[0]), min(r.count-1, r.count*end/lateHop); got != float64(want) {
			t.Fatal(end, got, want)
		}
	}
}

func TestSpectrumSum(t *testing.T) {
	for _, n := range []int{0, 1, 2, 3, hop + 1, lateHop + 1, maxLateHop + 1} {
		a, b := make([]complex128, n), make([]complex128, n)
		got, want := make([]complex128, n+2), make([]complex128, n+2)
		for k := range 7 {
			for i := range n {
				x := float64(7*i + k)
				a[i] = complex(math.Sin(x), math.Cos(.19*x))
				b[i] = complex(math.Cos(.23*x), math.Sin(.61*x))
			}
			addSpectrum(got[1:n+1], a, b)
			addSpectrumGo(want[1:n+1], a, b)
			if !slices.Equal(got, want) {
				t.Fatal("different partition sum", n, k)
			}
		}
	}
}

func TestRoomStereoSchedule(t *testing.T) {
	const n = maxRoomTaps
	taps := make([]float32, n)
	for i := range taps {
		taps[i] = float32(.001 * math.Sin(.19*float64(i)))
	}
	taps[1023], taps[1024], taps[n-1] = .3, -.2, .1
	c := chain{stages: []stage{{ir: &fir{taps: taps}, second: &irChannel{ir: &fir{taps: taps}}}}}
	c.partitionIRs([]Block{{Kind: "ir", Role: "room"}}, partitionBudget-2*partitionBytes(n))
	s := &c.stages[0]
	src := make([]float32, 3*n+1024)
	for i := range 2 * n {
		src[i] = float32(math.Cos(.61 * float64(i)))
	}
	want := slices.Clone(src)
	newPartitioned(taps).process(want)
	for ch, f := range []*fir{s.ir, s.second.ir} {
		for run := range 2 {
			if run != 0 {
				f.process(slices.Clone(src[:n+193]))
				f.reset()
			}
			if r := f.tail.late; r == nil || len(r.output) != 1024 || r.offset != ch*512 {
				t.Fatal("wrong late FFT schedule", ch, run)
			}
			got := slices.Clone(src)
			for i := 0; i < len(got); {
				end := min(i+1+i%768, len(got))
				f.process(got[i:end])
				i = end
			}
			var peak float64
			for i, v := range got {
				peak = max(peak, math.Abs(float64(v-want[i])))
			}
			t.Log("channel", ch, "run", run, "peak error", peak)
			if !(peak < 1e-6) {
				t.Fatal("stereo tail mismatch")
			}
		}
	}
}

func TestRoomStereoBudget(t *testing.T) {
	for _, n := range []int{longStereoRoom - 1, longStereoRoom, longStereoRoom + 1, maxRoomTaps} {
		taps := make([]float32, n)
		cost := 2 * lateExtra(n, maxLateHop)
		for _, budget := range []int{cost - 1, cost} {
			c := chain{stages: []stage{{ir: &fir{taps: taps}, second: &irChannel{ir: &fir{taps: taps}}}}}
			left := c.partitionIRs([]Block{{Kind: "ir", Role: "reverb"}}, budget)
			want := lateHop
			if n >= longStereoRoom && budget >= cost {
				want = maxLateHop
			}
			s := &c.stages[0]
			if left != budget-2*lateExtra(n, want) || left < 0 || len(s.ir.tail.late.output) != want || len(s.second.ir.tail.late.output) != want {
				t.Fatal(n, budget, want, left)
			}
		}
	}
}
