package dsp

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestPitch(t *testing.T) {
	for _, p := range []Pitch{{-25, 1}, {25, 1}, {1, -.1}, {1, 1.1}, {1, float32(math.NaN())}} {
		if p.Validate() == nil {
			t.Fatal(p)
		}
	}
	if (Pitch{0, 1}).prepare() != nil || (Pitch{12, 0}).prepare() != nil {
		t.Fatal("bypass")
	}
	for _, n := range []int{-24, -12, -1, 1, 7, 12, 24} {
		x := make([]float32, 16384)
		for i := range x {
			x[i] = float32(math.Sin(float64(i) * .04))
		}
		y, z := slices.Clone(x), slices.Clone(x)
		s := (Pitch{n, 1}).prepare()
		if !s.process(y) {
			t.Fatal(n)
		}
		partial := (Pitch{n, .5}).prepare()
		for i := 0; i < len(z); {
			j := min(len(z), i+1+i%512)
			if !partial.process(z[i:j]) {
				t.Fatal(n)
			}
			i = j
		}
		for i := range x {
			if z[i] != (x[i]+y[i])*.5 {
				t.Fatalf("shift=%d sample=%d", n, i)
			}
		}
	}
}

func TestPitchChord(t *testing.T) {
	for _, n := range []int{-24, -12, -7, -2, -1, 7, 12, 24} {
		impulse := make([]float32, 2*pitchHistory)
		impulse[0] = 1
		p := Pitch{n, 1}
		if !p.prepare().process(impulse) {
			t.Fatal(n)
		}
		peak := 0
		for i, a := range impulse {
			if math.Abs(float64(a)) > math.Abs(float64(impulse[peak])) {
				peak = i
			}
		}
		if peak == 0 || peak >= pitchHistory {
			t.Fatal("delay", n, peak)
		}
		for _, v := range impulse[pitchHistory:] {
			if v != 0 {
				t.Fatal("tail", n)
			}
		}
		// 4:5:6 major triad, one second after warmup.
		notes := []float64{200, 250, 300}
		x := make([]float32, 48000+pitchHistory)
		for i := range x {
			for _, hz := range notes {
				x[i] += .2 * float32(math.Sin(2*math.Pi*hz*float64(i)/48000))
			}
		}
		if !p.prepare().process(x) {
			t.Fatal(n)
		}
		x = x[pitchHistory:]
		var energy float64
		residual := make([]float64, len(x))
		for i, a := range x {
			residual[i] = float64(a)
			energy += float64(a) * float64(a)
		}
		for _, hz := range notes {
			target := hz * math.Exp2(float64(n)/12)
			var best, errHz float64
			for j := -10; j <= 10; j++ {
				offset := float64(j) * .5
				var re, im float64
				for i, v := range x {
					sn, cs := math.Sincos(2 * math.Pi * (target + offset) * float64(i) / 48000)
					re += float64(v) * cs
					im += float64(v) * sn
				}
				if j == 0 {
					for i := range residual {
						sn, cs := math.Sincos(2 * math.Pi * target * float64(i) / 48000)
						residual[i] -= 2 * (sn*im + cs*re) / 48000
					}
				}
				amp := 2 * math.Hypot(re, im) / 48000
				if amp > best {
					best, errHz = amp, offset
				}
			}
			if best < .1 || math.Abs(errHz) > 3 {
				t.Errorf("%+d target %.2f amplitude %.3f offset %.1f", n, target, best, errHz)
			}
			t.Logf("%+d target %.2f amplitude %.3f offset %.1f", n, target, best, errHz)

		}
		var noise float64
		for _, r := range residual {
			noise += r * r
		}
		t.Logf("%+d impulse peak %d samples, residual %.2f%%", n, peak, 100*noise/energy)
	}
}

func TestPitchOrder(t *testing.T) {
	// Compare one complete rig with Gate -> shift -> NAM in separate passes.
	rig := Rig{Gate: Gate{Enabled: true, Threshold: -20, Hold: 1, Release: 1, Range: 40}, Pitch: Pitch{7, 1}, Blocks: []Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1}}}
	actual, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	x := make([]float32, 16384)
	for i := range x {
		x[i] = float32(.3 * math.Sin(float64(i)*.1))
		if i%500 < 250 {
			x[i] *= .01
		}
	}
	y := slices.Clone(x)
	var gate gateState
	gate.process(y, actual.effects.Load().gate)
	if !rig.Pitch.prepare().process(y) {
		t.Fatal("pitch")
	}
	rig.Pitch, rig.Gate = Pitch{}, DefaultGate()
	expected, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	actual.SetMuted(false)
	expected.SetMuted(false)
	if !actual.Process(x, x) || !expected.Process(y, y) || !slices.Equal(x, y) || slices.Max(x) == 0 {
		t.Fatal("signal order")
	}
	if n := testing.AllocsPerRun(100, func() {
		if !actual.Process(x[:128], y[:128]) {
			t.Fatal("process")
		}
	}); n != 0 {
		t.Fatal(n)
	}
}

func TestLiveToneDown(t *testing.T) {
	// Unity input must stay at unity even while the new delay fills.
	// Allow float32 interpolation and crossfade rounding only.
	render := func(step int, constant bool) []float32 {
		var c chain
		var y []float32
		for _, edit := range []struct{ semi, n int }{{0, 128}, {-1, 4000}, {-2, 5000}, {0, 800}, {-1, 600}, {-2, 100}, {0, 1000}} {
			s := (Pitch{edit.semi, 1}).prepare()
			for left := edit.n; left > 0; {
				n := min(left, step)
				x := make([]float32, n)
				for i := range x {
					x[i] = 1
					if !constant {
						x[i] = float32(math.Sin(.025 * float64(len(y)+i)))
					}
				}
				if !c.applyPitch(x, s) {
					t.Fatal("pitch fault")
				}
				for i, v := range x {
					if constant && math.Abs(float64(v)-1) > 1e-6 {
						t.Fatalf("drop at %d: %g", len(y)+i, v)
					}
					if !constant && edit.semi == 0 && edit.n-left+i >= fadeSamples && v != float32(math.Sin(.025*float64(len(y)+i))) {
						t.Fatal("dry tail")
					}
				}
				y = append(y, x...)
				left -= n
			}
		}
		return y
	}
	render(128, true)
	if !slices.Equal(render(512, false), render(37, false)) {
		t.Fatal("block-dependent pitch")
	}
}

// Compare search cost separately from interpolation and the rest of the Rig.
func BenchmarkPitchMatch(b *testing.B) {
	for _, name := range []string{"chord", "noise", "silence"} {
		b.Run(name, func(b *testing.B) {
			s := (Pitch{-2, 1}).prepare()
			rng := rand.New(rand.NewPCG(1, 2))
			for i := range s.history {
				switch name {
				case "chord":
					for _, hz := range []float64{82.41, 123.47, 164.81} {
						s.history[i] += .2 * float32(math.Sin(2*math.Pi*hz*float64(i)/48000))
					}
				case "noise":
					s.history[i] = rng.Float32() - .5
				}
			}
			b.ReportAllocs()
			for b.Loop() {
				s.pos = (s.pos + 1536) & pitchMask
				s.old = s.match() + s.drift*float64(s.hop)
			}
		})
	}
}

func TestToneDownLowE(t *testing.T) {
	const lowE = 82.40689
	for _, n := range []int{-1, -2} {
		var c chain
		c.applyPitch(make([]float32, 128), nil)
		s := (Pitch{n, 1}).prepare()
		x := make([]float32, pitchHistory+48000)
		for i := range x {
			x[i] = float32(.25 * math.Sin(2*math.Pi*lowE*float64(i)/48000))
		}
		for i := 0; i < len(x); i += 128 {
			if !c.applyPitch(x[i:min(i+128, len(x))], s) {
				t.Fatal("shift")
			}
		}
		// Average complete periods over a second. Five cents allows small
		// variations at grain joins but catches even a tenth of a semitone.
		first, last, count := 0, 0, 0
		for i := pitchHistory; i < len(x); i++ {
			if x[i-1] <= 0 && x[i] > 0 {
				if count == 0 {
					first = i
				}
				last = i
				count++
			}
		}
		if count < 2 {
			t.Fatal("missing cycles")
		}
		hz := 48000 * float64(count-1) / float64(last-first)
		cents := 1200*math.Log2(hz/lowE) - 100*float64(n)
		t.Logf("%+d low E %.3f Hz (%+.2f cents)", n, hz, cents)
		if math.Abs(cents) > 5 {
			t.Fatal("low E out of tune")
		}
	}
}

// A single pick after a rest should not become two distinct attacks.
// Compare energy outside a 1 ms window around the strongest impulse.
func TestToneDownAttack(t *testing.T) {
	for _, n := range []int{-1, -2} {
		var worst float64
		lo, hi := pitchHistory, 0
		for phase := 0; phase < 256; phase += 17 {
			start := pitchHistory + phase
			x := make([]float32, start+4096)
			x[start] = 1
			if !(Pitch{n, 1}).prepare().process(x) {
				t.Fatal(n)
			}
			peak := start
			for i, v := range x {
				if math.Abs(float64(v)) > math.Abs(float64(x[peak])) {
					peak = i
				}
			}
			lo, hi = min(lo, peak-start), max(hi, peak-start)
			var total, out float64
			for i, v := range x {
				e := float64(v) * float64(v)
				total += e
				if i < peak-24 || i > peak+24 {
					out += e
				}
			}
			if total < .1 {
				t.Fatalf("%d phase %d lost attack", n, phase)
			}
			worst = max(worst, out/total)
		}
		t.Logf("%d delay %d..%d samples, secondary energy %.3f%%", n, lo, hi, 100*worst)
		if worst > .01 || hi-lo > 1 {
			t.Error("split or unstable attack")
		}
	}
}

func TestToneDownSustain(t *testing.T) {
	for _, n := range []int{-1, -2} {
		for _, notes := range [][]float64{{82.40689}, {82.40689, 123.47083, 164.81378}, {110, 138.5913, 164.81378}} {
			x := make([]float32, 48000+pitchHistory)
			var freqs []float64
			for _, hz := range notes {
				for h := 1; h <= 6; h++ {
					f := hz * float64(h)
					if !slices.Contains(freqs, f) {
						freqs = append(freqs, f)
					}
					for i := range x {
						x[i] += float32(.1 / float64(h) * math.Sin(2*math.Pi*f*float64(i)/48000))
					}
				}
			}
			if !(Pitch{n, 1}).prepare().process(x) {
				t.Fatal(n)
			}
			y := x[pitchHistory:]
			var energy, rest float64
			for _, v := range y {
				energy += float64(v) * float64(v)
			}
			for _, f := range freqs {
				step := 2 * math.Pi * f * math.Exp2(float64(n)/12) / 48000
				var re, im float64
				for i, v := range y {
					sn, cs := math.Sincos(float64(i) * step)
					re += cs * float64(v)
					im += sn * float64(v)
				}
				for i := range y {
					sn, cs := math.Sincos(float64(i) * step)
					y[i] -= float32(2 * (re*cs + im*sn) / 48000)
				}
			}
			for _, v := range y {
				rest += float64(v) * float64(v)
			}
			t.Logf("%d %v residual %.4f%%", n, notes, 100*rest/energy)
			// Keep at least 90% of the chord energy at the shifted partials.
			if energy < 1 || rest/energy > .10 {
				t.Error("missing sustain or excessive chord modulation")
			}
			if len(notes) == 1 && rest/energy > .001 {
				t.Error("sustained low E sidebands above -30 dB")
			}
		}
	}
}

func TestToneDownRetarget(t *testing.T) {
	var c chain
	a, b := (Pitch{-1, 1}).prepare(), (Pitch{-2, 1}).prepare()
	// The last input sample still belongs to the delay line. It must
	// survive a change of interval and must not emerge at dry timing.
	x := make([]float32, 512)
	x[511] = 1
	if !c.applyPitch(x, a) {
		t.Fatal("prime")
	}
	clear(x)
	x[0] = 1
	if !c.applyPitch(x, b) || x[0] != 0 || slices.Max(x) < .5 || c.pitch != b || c.pitchFade != fadeSamples {
		t.Fatal("lost history or dry leak")
	}
}

func TestToneDownBound(t *testing.T) {
	s := (Pitch{-2, 1}).prepare()
	rng := rand.New(rand.NewPCG(3, 4))
	var x [128]float32
	for range 2000 {
		for i := range x {
			x[i] = rng.Float32() - .5
		}
		if !s.process(x[:]) || min(s.old, s.fresh) < s.start || max(s.old, s.fresh) > s.start+downMaxTravel+56 {
			t.Fatal("delay escaped bounds", s.old, s.fresh)
		}
	}
}

// Measure the older read head, even when its crossfade weight is small.
// Discard startup and sample every frame for two seconds at 48 kHz.
func TestToneDownLatency(t *testing.T) {
	for _, n := range []int{-1, -2} {
		for _, notes := range [][]float64{{329.62756}, {82.40689}, {82.40689, 123.47083, 164.81378}, {110, 138.5913, 164.81378}, nil} {
			s := (Pitch{n, 1}).prepare()
			rng := rand.New(rand.NewPCG(3, 4))
			var delays []float64
			var sum float64
			for i := range 144000 {
				var x [1]float32
				if notes == nil {
					x[0] = rng.Float32() - .5
				}
				for _, hz := range notes {
					for h := 1; h <= 6; h++ {
						x[0] += float32(.1 / float64(h) * math.Sin(2*math.Pi*hz*float64(h)*float64(i)/48000))
					}
				}
				if !s.process(x[:]) {
					t.Fatal(n)
				}
				if i >= 48000 {
					delay := (max(s.old, s.fresh) - s.drift) / 48
					delays = append(delays, delay)
					sum += delay
				}
			}
			slices.Sort(delays)
			peak := delays[len(delays)-1]
			t.Logf("%d %v mean %.2f p99 %.2f max %.2f ms", n, notes, sum/float64(len(delays)), delays[len(delays)*99/100-1], peak)
			if peak > 14.5 || (len(notes) > 1 && peak > 11) {
				t.Error("excess delay")
			}
		}
	}
}

// Superimpose a sharp pick on an uninterrupted chord. The old chord
// must not hold the next attack back while waiting for a long period.
func TestToneDownRepick(t *testing.T) {
	for _, n := range []int{-1, -2} {
		var worst int
		for phase := 0; phase < 16000; phase += 997 {
			start := 48000 + phase
			x := make([]float32, start+2400)
			for i := range x {
				for _, hz := range []float64{110, 138.5913, 164.81378} {
					x[i] += .04 * float32(math.Sin(2*math.Pi*hz*float64(i)/48000))
				}
			}
			x[start] += .75
			if !(Pitch{n, 1}).prepare().process(x) {
				t.Fatal(n)
			}
			peak := start
			for i := start; i < len(x); i++ {
				if x[i] > x[peak] {
					peak = i
				}
			}
			if x[peak] < .3 {
				t.Fatal("lost attack")
			}
			worst = max(worst, peak-start)
		}
		t.Logf("%d worst repick %d samples", n, worst)
		if worst > 96 {
			t.Error("strong pick delayed by over 2 ms")
		}
	}
}

func TestPitchLiveFill(t *testing.T) {
	for n := -24; n <= 24; n++ {
		if n == 0 {
			continue
		}
		s := (Pitch{n, 1}).prepare()
		c := chain{pitchStarted: true}
		var x [128]float32
		for i := 0; i < pitchHistory; i += len(x) {
			for j := range x {
				x[j] = .25
			}
			if !c.applyPitch(x[:], s) || slices.Min(x[:]) < .2499 {
				t.Fatalf("%+d at %d minimum %g", n, i, slices.Min(x[:]))
			}
		}
		if c.pitchFade != fadeSamples {
			t.Fatal("never enabled", n)
		}
	}
}
