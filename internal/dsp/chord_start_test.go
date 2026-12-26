package dsp

import (
	"math"
	"math/rand/v2"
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

// These tones have the same apparent frequency after decimation by 16.
// Only the upper one should earn a second voice, and only after settling.
func TestToneDownFoldedPeak(t *testing.T) {
	const low = 225 * peakSpacing
	const high = peakRate - low
	for _, hz := range []float64{low, high} {
		s := (Pitch{-2, 1}).prepare()
		for i := range s.history {
			v := .1 * math.Sin(2*math.Pi*32*peakSpacing*float64(i)/48000)
			v += .05 * math.Sin(2*math.Pi*hz*float64(i)/48000)
			s.history[i] = float32(v)
		}
		s.onset.frames = peakWindow
		s.trackPeaks()
		c := &s.onset.chord
		if c.count != 2 || c.matchPeak(low) < 0 || c.matchPeak(high) >= 0 {
			t.Fatal("unexpected initial peaks", hz)
		}
		c.age = peakWindow
		for range 2 {
			s.onset.frames = peakWindow
			s.trackPeaks()
		}
		want := 2
		if hz == high {
			want++
		}
		if c.count != want || c.matchPeak(hz) < 0 || c.release != 0 {
			t.Fatal("incorrect or duplicate upper partial", hz, c.count)
		}
	}
}

// Keep the pre-regression sustain limits for chords whose upper partials
// can fold into the low-frequency analysis. Each limit is rounded up to
// the next hundredth of a percentage point.
func TestToneDownUpperPartials(t *testing.T) {
	for _, tc := range []struct {
		name           string
		notes          []int
		shift, stagger int
		limit          float64
	}{
		{"C", []int{48, 52, 55, 60, 64}, -2, 0, 3.23},
		{"G", []int{43, 47, 50, 55, 59, 67}, -2, 0, 2.67},
		{"Em", []int{40, 47, 52, 55, 59, 64}, -2, 480, 2.57},
		{"Cmaj7", []int{48, 52, 55, 59, 64}, -2, 480, 2.93},
		{"B7", []int{47, 51, 57, 59, 66}, -1, 480, 2.94},
	} {
		t.Run(tc.name, func(t *testing.T) {
			x := voicingSignal(tc.notes, 144000, tc.stagger)
			if !(Pitch{tc.shift, 1}).prepare().process(x) {
				t.Fatal("nonfinite")
			}
			rest := voicingResidual(x[48000:], tc.notes, tc.shift)
			t.Logf("1–3 s residual %.4f%%", rest)
			if !(rest <= tc.limit) {
				t.Errorf("sustain exceeds %.2f%%", tc.limit)
			}
		})
	}
}

// Replay two high-to-low strums from the varied phase sweep. Each seed
// starts at the first string of that case, independent of test order.
func TestToneDownLateBass(t *testing.T) {
	for _, tc := range []struct {
		name   string
		notes  []int
		hi, lo uint64
		limit  float64
	}{
		{"Gmaj7", []int{43, 47, 50, 55, 59, 66}, 0x0bc7dd09f19dd488, 0x98f7160a05e066e9, 36.49},
		{"C7", []int{48, 55, 58, 64, 67}, 0xdd4fae0f3aa795c7, 0x4c2f8d8c69c176bd, 12.81},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rng := rand.New(rand.NewPCG(tc.hi, tc.lo))
			x := make([]float32, 12000)
			for k, note := range tc.notes {
				onset := (len(tc.notes) - 1 - k) * 864 // 18 ms between strings
				if onset > 0 {
					onset += rng.IntN(61) - 30
				}
				amp := .025 + .05*rng.Float64()
				for h := 1; h <= 6; h++ {
					phase := rng.Float64() * math.Pi * 2
					step := 2 * math.Pi * noteHz(note) * float64(h) / 48000
					for i := range x[onset:] {
						x[onset+i] += float32(min(1., float64(i)/96) * amp / float64(h) * math.Sin(step*float64(i)+phase))
					}
				}
			}
			s := (Pitch{-2, 1}).prepare()
			for block := range slices.Chunk(x, 37) {
				if !s.process(block) {
					t.Fatal("nonfinite")
				}
			}
			attack := voicingResidual(x, tc.notes, -2)
			t.Logf("first 250 ms residual %.4f%%", attack)
			if !(attack <= tc.limit) {
				t.Errorf("attack exceeds %.2f%%", tc.limit)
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
