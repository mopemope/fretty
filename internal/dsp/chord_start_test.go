package dsp

import (
	"math"
	"slices"
	"testing"
)

// Exercise both independent peaks and a shared period. Require a clear
// attack improvement over the unprimed Cmaj7, F and E7. Measure sustained
// notes separately after one second of warmup.
func TestToneDownAcquisition(t *testing.T) {
	for _, tc := range []struct {
		name            string
		notes           []int
		shift, stagger  int
		attack, sustain float64
	}{
		{"Cmaj7", []int{48, 52, 55, 59, 64}, -2, 0, 6, 4},
		{"F", []int{41, 48, 53, 57, 60, 65}, -2, 480, 18, 5.8},
		{"E7", []int{40, 47, 50, 56, 59, 64}, -2, 480, 17, 5},
		{"E7-together", []int{40, 47, 50, 56, 59, 64}, -2, 0, 10, 3.6},
		{"D7", []int{50, 57, 60, 66}, -1, 480, 10, 3},
		{"E", []int{40, 47, 52, 56, 59, 64}, -2, 480, 17, 5.2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := voicingSignal(tc.notes, 144000, tc.stagger)
			s := (Pitch{tc.shift, 1}).prepare()
			if !s.process(x) {
				t.Fatal("nonfinite")
			}
			attack := voicingResidual(x[:12000], tc.notes, tc.shift)
			next := voicingResidual(x[12000:24000], tc.notes, tc.shift)
			sustain := voicingResidual(x[48000:], tc.notes, tc.shift)
			t.Logf("residual %.3f / %.3f / %.3f%%", attack, next, sustain)
			if !(attack <= tc.attack && next <= 4 && sustain <= tc.sustain) {
				t.Error("unstable chord")
			}
		})
	}
}

// At -2 the first forced jump occurs 21 hops into these chords. Exercise
// both acquisition paths with the jump exactly on a block boundary.
func TestToneDownFirstJump(t *testing.T) {
	const start = 21 * downHop
	for _, tc := range []struct {
		notes   []int
		stagger int
		shared  bool
	}{
		{[]int{48, 52, 55, 59, 64}, 0, false},
		{[]int{41, 48, 53, 57, 60, 65}, 480, true},
	} {
		dry := voicingSignal(tc.notes, start+downHop, tc.stagger)
		want := slices.Clone(dry)
		if !(Pitch{-2, 1}).prepare().process(want) {
			t.Fatal("nonfinite")
		}
		s := (Pitch{-2, 1}).prepare()
		if !s.process(dry[:start]) || s.onset.chord.count != 0 {
			t.Fatal("expected no tracking before jump", tc.notes)
		}
		before, history := *s, *s.history
		var buf [downHop]float32
		allocs := testing.AllocsPerRun(5, func() {
			*s = before
			*s.history = history
			copy(buf[:], dry[start:])
			if !s.process(buf[:]) {
				t.Fatal("nonfinite")
			}
		})
		if c := &s.onset.chord; c.count == 0 || (c.period != 0) != tc.shared {
			t.Fatal("unexpected tracking mode", tc.notes, c.count, c.period)
		}
		if allocs != 0 || !slices.Equal(buf[:], want[start:]) {
			t.Error("first jump allocated or changed with block size", tc.notes, allocs)
		}
	}
}

// A quiet continuation must not revive the louder start of a chord when
// the first read-head jump initializes the oscillators.
func TestToneDownFadingChord(t *testing.T) {
	peak := func(block []float32) float64 {
		return max(math.Abs(float64(slices.Min(block))), math.Abs(float64(slices.Max(block))))
	}
	for _, tc := range []struct {
		notes   []int
		stagger int
	}{
		{[]int{48, 52, 55, 59, 64}, 0},
		{[]int{41, 48, 53, 57, 60, 65}, 480},
	} {
		for _, end := range []int{3500, 4736, 5150, 5350, 5500} {
			x := voicingSignal(tc.notes, 9000, tc.stagger)
			for i := range x {
				x[i] *= float32(max(.005, min(1., float64(end-i)/100)))
			}
			quiet := peak(x[end:])
			s := (Pitch{-2, 1}).prepare()
			if !s.process(x) {
				t.Fatal("nonfinite")
			}
			// After the 696-sample read-head bound allow 6 dB for
			// interpolation and phase changes on the remaining quiet chord.
			if got := peak(x[end+696:]); got > 2*quiet {
				t.Errorf("%v at %d replayed attack %g over %g", tc.notes, end, got, quiet)
			}
		}
	}
}
