package dsp

import (
	"math"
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
	for _, n := range []int{-24, -12, -7, 7, 12, 24} {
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
