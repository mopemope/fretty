package dsp

import (
	"math"
	"slices"
	"testing"
)

func chordSignal(n int) []float32 {
	x := make([]float32, n)
	for i := range x {
		for _, hz := range []float64{110, 138.5913, 164.81378} {
			for h := 1; h <= 6; h++ {
				x[i] += float32(.1 / float64(h) * math.Sin(2*math.Pi*hz*float64(h)*float64(i)/48000))
			}
		}
	}
	return x
}

func TestChordResponse(t *testing.T) {
	x := chordSignal(72000)
	for _, n := range []int{-1, -2} {
		var delays []int
		for phase := 0; phase < 16000; phase += 997 {
			start := 48000 + phase
			y := slices.Clone(x[:start+4800])
			for i := range y[start:] {
				y[start+i] *= float32(max(0., 1-float64(i)/96))
			}
			if !(Pitch{n, 1}).prepare().process(y) {
				t.Fatal(n)
			}
			var end int
			// Mute the strings over 2 ms. Find the first 5 ms window
			// after which RMS stays below -60 dBFS, at 1 ms resolution.
			for i := start; i+240 <= len(y); i += 48 {
				var energy float64
				for _, v := range y[i : i+240] {
					energy += float64(v) * float64(v)
				}
				if energy > 240*1e-6 {
					end = i + 48 - start
				}
			}
			delays = append(delays, end/48)
		}
		t.Log(n, delays)
		// 2 ms release plus the bounded read delay.
		if slices.Max(delays) > 17 {
			t.Error("chord rang past release")
		}
	}
}

func TestChordContinuity(t *testing.T) {
	x := chordSignal(96000)
	render := func(size int) []float32 {
		var c chain
		a, b := (Pitch{-1, 1}).prepare(), (Pitch{-2, 1}).prepare()
		y := slices.Clone(x)
		for i := 0; i < len(y); {
			s := a
			end := min(i+size, len(y))
			if i < 48000 {
				end = min(end, 48000)
			} else {
				s = b
			}
			if !c.applyPitch(y[i:end], s) {
				t.Fatal("shift")
			}
			i = end
			if i == 48000 && s.onset.chord.period == 0 {
				t.Fatal("tracking inactive")
			}
		}
		if b.onset.chord.period == 0 || b.onset.chord.ratio != 1-b.drift {
			t.Fatal("interval change lost tracking")
		}
		c.muted = true
		if !c.applyPitch([]float32{1}, b) {
			t.Fatal("mute")
		}
		c.muted = false
		silence := make([]float32, 512)
		if !c.applyPitch(silence, b) || slices.ContainsFunc(silence, func(v float32) bool { return v != 0 }) {
			t.Fatal("stale chord")
		}
		return y
	}
	y := render(512)
	if !slices.Equal(y, render(37)) {
		t.Fatal("block-dependent tracking")
	}
	// Neither a silent chord nor a large level boost should pass the
	// residual test. Check each fundamental within 1 dB after acquisition.
	for i, n := range []int{-1, -2} {
		for _, hz := range []float64{110, 138.5913, 164.81378} {
			var re, im float64
			part := y[i*48000+12000 : (i+1)*48000]
			for j, v := range part {
				sn, cs := math.Sincos(2 * math.Pi * hz * math.Exp2(float64(n)/12) * float64(j) / 48000)
				re += cs * float64(v)
				im += sn * float64(v)
			}
			db := 20 * math.Log10(2*math.Hypot(re, im)/float64(len(part))/.1)
			t.Logf("%d %.2f Hz %+.2f dB", n, hz, db)
			if math.Abs(db) > 1 {
				t.Fatal("chord level")
			}
		}
	}
}

// Profile the phase correction separately from the pitch reader and Rig.
func BenchmarkChordBank(b *testing.B) {
	for _, skip := range []float64{0, 320.25} {
		name := "steady"
		if skip != 0 {
			name = "overlap"
		}
		b.Run(name, func(b *testing.B) {
			var bank chordBank
			bank.follow(1740, .109)
			in := chordSignal(downHop)
			b.ReportAllocs()
			for b.Loop() {
				bank.jump(skip)
				for i, x := range in {
					bank.sample(x, float32(i)/downHop)
				}
			}
		})
	}
}

func BenchmarkChordShift(b *testing.B) {
	for i, name := range []string{"half", "whole"} {
		semi := -1 - i
		b.Run(name, func(b *testing.B) {
			s := (Pitch{semi, 1}).prepare()
			x := chordSignal(96000)
			var y [128]float32
			pos := 0
			run := func() {
				copy(y[:], x[pos:])
				if !s.process(y[:]) {
					b.Fatal("shift")
				}
				pos = (pos + len(y)) % len(x)
			}
			for range 48000 / len(y) {
				run()
			}
			if s.onset.chord.period == 0 {
				b.Fatal("not tracking")
			}
			b.ReportAllocs()
			for b.Loop() {
				run()
			}
		})
	}
}

// Compare the cached, unrolled path against the scalar equations. A jump
// ends just short of w=1, so the next steady hop must refresh its reference.
func TestChordPhaseReference(t *testing.T) {
	var c chordBank
	c.follow(1740, .109)
	var values [chordPartials]complex128
	input := chordSignal(downHop)
	for _, skip := range []float64{0, 320.25, 0, 0, 175.5, 301, 0} {
		c.jump(skip)
		for j, x := range input {
			w := float32(j) / downHop
			w = w * w * (3 - 2*w)
			var pred, out float64
			var refs [chordPartials]complex128
			for i, v := range values {
				b := &c.bins[i]
				refs[i] = b.old + complex(float64(w), 0)*(b.fresh-b.old)
				pred += real(v * refs[i])
				out += real(v)
			}
			want := float32(float64(x) + (out - pred))
			if got := c.sample(x, w); got != want {
				t.Fatalf("skip=%g frame=%d got %g want %g", skip, j, got, want)
			}
			for i, r := range refs {
				update := complex((float64(x)-pred)*.003, 0) * complex(real(r), -imag(r))
				values[i] = (values[i] + update) * c.voices[i].step
			}
		}
	}
}
