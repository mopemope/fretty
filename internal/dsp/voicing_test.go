package dsp

import (
	"math"
	"slices"
	"testing"
)

var voicings = []struct {
	name  string
	notes []int
}{
	{"E", []int{40, 44, 47}},
	{"E7", []int{40, 47, 50, 56, 59, 64}},
	{"Dmaj7", []int{50, 57, 61, 66}},
	{"G", []int{43, 47, 50}},
	{"Am", []int{45, 48, 52}},
	{"open-G", []int{43, 47, 50, 55, 59, 67}},
	{"open-Am", []int{45, 52, 57, 60, 64}},
	{"open-Em", []int{40, 47, 52, 55, 59, 64}},
}

func noteHz(note int) float64 { return 440 * math.Exp2(float64(note-69)/12) }

func voicingSignal(notes []int, frames, stagger int) []float32 {
	x := make([]float32, frames)
	for k, note := range notes {
		for h := 1; h <= 6; h++ {
			step := 2 * math.Pi * noteHz(note) * float64(h) / 48000
			for i := range x[k*stagger:] {
				x[k*stagger+i] += float32(.05 / float64(h) * math.Sin(step*float64(i)))
			}
		}
	}
	return x
}

// Goertzel magnitude on a 0.25 Hz grid around the expected fundamental.
func voicingPeak(x []float32, target float64) (offset, level float64) {
	for k := -24; k <= 24; k++ {
		hz := float64(k) / 4
		a := 2 * math.Cos(2*math.Pi*(target+hz)/48000)
		var u, v float64
		for _, s := range x {
			u, v = float64(s)+a*u-v, u
		}
		amp := 2 * math.Sqrt(u*u+v*v-a*u*v) / float64(len(x))
		if amp > level {
			offset, level = hz, amp
		}
	}
	return
}

// Subtract projections onto the expected partials twice to reduce leakage
// between nearby partials. The remaining energy is an upper bound on the
// residual of a joint least-squares fit.
func voicingResidual(x []float32, notes []int, shift int) float64 {
	r := make([]float64, len(x))
	var total, rest float64
	for i, v := range x {
		r[i] = float64(v)
		total += r[i] * r[i]
	}
	for range 2 {
		for _, note := range notes {
			for h := 1; h <= 6; h++ {
				step := rotation(2 * math.Pi * noteHz(note+shift) * float64(h) / 48000)
				v := complex(1., 0)
				var fit complex128
				for _, y := range r {
					fit += complex(y, 0) * v
					v *= step
				}
				v = complex(2/float64(len(x)), 0)
				for i := range r {
					r[i] -= real(v)*real(fit) + imag(v)*imag(fit)
					v *= step
				}
			}
		}
	}
	for _, y := range r {
		rest += y * y
	}
	return 100 * rest / total
}

func TestToneDownVoicings(t *testing.T) {
	for _, ch := range voicings {
		x := voicingSignal(ch.notes, 144000, 0)
		for _, n := range []int{-1, -2} {
			s := (Pitch{n, 1}).prepare()
			y := slices.Clone(x)
			var lag float64
			for i := range y {
				if !s.process(y[i : i+1]) {
					t.Fatal("nonfinite")
				}
				lag = max(lag, max(s.old, s.fresh)-s.drift)
			}
			y = y[48000:]
			for _, note := range ch.notes {
				hz := noteHz(note + n)
				offset, level := voicingPeak(y, hz)
				t.Logf("%s %d %.3f Hz offset %+.2f level %.4f", ch.name, n, hz, offset, level)
				// Within one grid step and still audible even with overlapping octaves.
				if math.Abs(offset) > .25 || level < .018 || level > .11 {
					t.Errorf("%s %d lost or detuned note %d", ch.name, n, note)
				}
			}
			rest := voicingResidual(y, ch.notes, n)
			t.Logf("%s %d residual %.3f%% max lag %.3f ms", ch.name, n, rest, lag/48)
			// Keep the existing sustain and read-head budgets for every voicing.
			if !(rest <= 10) || lag > 696 {
				t.Errorf("%s %d residual or lag", ch.name, n)
			}
		}
	}
}

// Start with a strum, switch intervals on a sustained chord, then change
// chords without a rest. Align both edits independently of block size.
func TestToneDownStrum(t *testing.T) {
	g, am := []int{43, 47, 50, 55, 59, 67}, []int{45, 52, 57, 60, 64}
	dry := append(voicingSignal(g, 96000, 480), voicingSignal(am, 96000, 480)...)
	render := func(block int) []float32 {
		var c chain
		a, b := (Pitch{-1, 1}).prepare(), (Pitch{-2, 1}).prepare()
		x := slices.Clone(dry)
		for i := 0; i < len(x); {
			next, end := b, min(i+block, len(x))
			if i < 48000 {
				next, end = a, min(end, 48000)
			}
			if !c.applyPitch(x[i:end], next) {
				t.Fatal("nonfinite")
			}
			if i == 48000 && (b.onset.chord.count == 0 || b.onset.chord.period != 0 || b.onset.chord.ratio != 1-b.drift) {
				t.Fatal("independent tracking lost on retarget")
			}
			i = end
		}
		c.muted = true
		if !c.applyPitch([]float32{0}, b) {
			t.Fatal("mute")
		}
		c.muted = false
		silence := make([]float32, 2*pitchHistory)
		if !c.applyPitch(silence, b) || slices.ContainsFunc(silence, func(v float32) bool { return v != 0 }) || b.onset.chord.count != 0 {
			t.Fatal("stale chord after mute")
		}
		return x
	}
	x := render(37)
	if !slices.Equal(x, render(512)) {
		t.Fatal("block-dependent strum")
	}
	for _, a := range []struct {
		start, shift int
		notes        []int
	}{{24000, -1, g}, {72000, -2, g}, {144000, -2, am}} {
		rest := voicingResidual(x[a.start:a.start+24000], a.notes, a.shift)
		t.Logf("strum at %.1f s residual %.2f%%", float64(a.start)/48000, rest)
		if !(rest <= 10) {
			t.Error("unstable sustain")
		}
	}
}

func TestToneDownPeakRepick(t *testing.T) {
	for _, n := range []int{-1, -2} {
		s := (Pitch{n, 1}).prepare()
		x := voicingSignal([]int{45, 48, 52}, 48000, 0)
		if !s.process(x) || s.onset.chord.count == 0 || s.onset.chord.period != 0 {
			t.Fatal("missing peaks")
		}
		// A hard low-E attack, then a 5 Hz vibrato of approximately 20 cents.
		var phase float64
		for i := range x {
			phase += 2 * math.Pi * noteHz(40) * (1 + .012*math.Sin(2*math.Pi*5*float64(i)/48000)) / 48000
			x[i] = .1 * float32(math.Sin(phase))
		}
		x[0] += .8
		if !s.process(x) {
			t.Fatal("nonfinite")
		}
		peak := slices.Index(x, slices.Max(x))
		t.Logf("%d repick delay %d samples", n, peak)
		if peak > 96 || x[peak] < .3 || s.onset.chord.count != 0 {
			t.Fatal("delayed attack or stale chord")
		}
		offset, level := voicingPeak(x[4800:], noteHz(40+n))
		if math.Abs(offset) > .25 || level < .08 {
			t.Fatal("vibrato", offset, level)
		}
	}
}

func TestToneDownPeakScan(t *testing.T) {
	s := (Pitch{-2, 1}).prepare()
	// One impulse halfway through the Hann window has a flat spectrum.
	for _, window := range []int{firstWindow, peakWindow} {
		clear(s.history[:])
		s.history[pitchHistory-window/2] = 1
		if got := s.peaks(window); got.count != 0 {
			t.Fatal("tracked an impulse", window)
		}
	}
	dry := voicingSignal([]int{43, 47, 50, 55, 59, 67}, 24000, 0)
	buf := make([]float32, len(dry))
	// Include acquisition and subsequent rechecks in every timed call.
	if allocs := testing.AllocsPerRun(5, func() {
		s.pos, s.age, s.onset = 0, 0, downState{}
		s.old, s.fresh = s.start, s.start
		clear(s.history[:])
		copy(buf, dry)
		if !s.process(buf) || s.onset.chord.count == 0 || s.onset.chord.period != 0 {
			t.Fatal("missing independent peaks")
		}
	}); allocs != 0 {
		t.Fatal("allocations during tracking", allocs)
	}
}

// A fast first lock must also survive the transition to a longer window.
// Measure the attack separately so a clean sustain cannot hide a bad jump.
func TestToneDownShortChords(t *testing.T) {
	const window = 12000 // 250 ms
	for _, ch := range voicings {
		for _, stagger := range []int{0, 480} {
			if stagger != 0 && len(ch.notes) < 4 {
				continue
			}
			for _, shift := range []int{-1, -2} {
				x := voicingSignal(ch.notes, 4*window, stagger)
				s := (Pitch{shift, 1}).prepare()
				if !s.process(x) {
					t.Fatal("nonfinite")
				}
				attack := voicingResidual(x[:window], ch.notes, shift)
				next := voicingResidual(x[window:2*window], ch.notes, shift)
				sustain := voicingResidual(x[2*window:], ch.notes, shift)
				t.Logf("%s %d stagger %d residual %.2f / %.2f / %.2f%%", ch.name, shift, stagger, attack, next, sustain)
				limit := 12.
				if stagger != 0 {
					limit = 20
				}
				if !(attack <= limit && next <= 4 && sustain <= 6) {
					t.Error("unstable attack or handoff")
				}
			}
		}
	}
}

// A wide strum has a substantial residual even when synthesized directly
// at the target pitch. Check the excess separately from the handoff.
func TestToneDownWideStrum(t *testing.T) {
	for _, notes := range [][]int{{40, 47, 50, 56, 59, 64}, {50, 57, 61, 66}} {
		for _, shift := range []int{-1, -2} {
			target := slices.Clone(notes)
			for i := range target {
				target[i] += shift
			}
			for _, stagger := range []int{240, 720, 960} {
				x := voicingSignal(notes, 48000, stagger)
				ref := voicingSignal(target, 12000, stagger)
				s := (Pitch{shift, 1}).prepare()
				if !s.process(x) {
					t.Fatal("nonfinite")
				}
				extra := voicingResidual(x[:12000], notes, shift) - voicingResidual(ref, target, 0)
				next := voicingResidual(x[12000:24000], notes, shift)
				t.Logf("%v %d stagger %d excess %.2f next %.2f", notes, shift, stagger, extra, next)
				if !(extra <= 12 && next <= 4) {
					t.Error("lost strum")
				}
			}
		}
	}
}
