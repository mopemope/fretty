package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestDriveFixedDelay(t *testing.T) {
	for _, factor := range []int{1, 2, 4} {
		for _, mode := range []string{"off", "zero", "dry"} {
			r := identityRig(t, "")
			r.Drive2x = true
			r.FX.Drive = Drive{Enabled: mode != "off", ToneHz: 5000, TightHz: 120, Mix: 100}
			if mode == "zero" {
				r.FX.Drive.Mix = 0
			}
			m, err := new(RigBuilder).PrepareFactor(r, factor)
			if err != nil {
				t.Fatal(err)
			}
			want := 48
			if factor > 1 {
				want += 48
			}
			if m.OversampleDelay() != want || m.OversampleFactor() != factor {
				t.Fatal(factor, mode, m.OversampleDelay())
			}
			m.SetBypass(mode == "dry")
			m.SetMuted(false)
			l, rch := make([]float32, 1024), make([]float32, 1024)
			l[512] = .5
			if ok, muted := m.ProcessStereoGeneration(l, rch, l, 0); !ok || muted || !slices.Equal(l, rch) || slices.Index(l, slices.Max(l)) != 512+want {
				t.Fatal(mode, factor)
			}
			if factor == 1 || mode == "dry" {
				l[512+want] -= .5
				if slices.ContainsFunc(l, func(v float32) bool { return v != 0 }) {
					t.Fatal("unaligned dry", mode, factor)
				}
			}
		}
	}
}

func TestDriveOversampledEdits(t *testing.T) {
	r := identityRig(t, "")
	r.Drive2x = true
	r.FX.Drive = Drive{Enabled: true, GainDB: 24, ToneHz: 5000, TightHz: 120, Mix: 75}
	run := func(size int) []float32 {
		m, err := r.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		out := make([]float32, 4096)
		for i := range out {
			out[i] = float32(.12 * math.Sin(.173*float64(i)))
		}
		start := 0
		for j, end := range []int{666, 767, 909, 1081, 1453, len(out)} {
			for i := start; i < end; {
				stop := min(i+size, end)
				if !m.Process(out[i:stop], out[i:stop]) {
					t.Fatal(i)
				}
				i = stop
			}
			e := m.Settings()
			e.FX.Drive.Mix = []int{0, 75, 23, 99, 64, 64}[j]
			if err := m.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
			start = end
		}
		m.SetMuted(true)
		m.SetMuted(false)
		var x [512]float32
		if !m.Process(x[:], nil) || x != [512]float32{} {
			t.Fatal("tail after mute")
		}
		if a := testing.AllocsPerRun(100, func() { m.Process(x[:], x[:]) }); a != 0 {
			t.Fatal(a)
		}
		return out
	}
	if !slices.Equal(run(512), run(17)) {
		t.Fatal("split mismatch")
	}
}

func TestDriveSpectrum(t *testing.T) {
	// One second of settled output gives integer bins. Check one
	// identified fold of the ninth harmonic and a separate bass tone.
	render := func(hz float64, tight int, hq bool) float64 {
		r := identityRig(t, "")
		r.Drive2x = hq
		r.FX.Drive = Drive{Enabled: true, GainDB: 24, ToneHz: 5000, LevelDB: -12, Mix: 100, TightHz: tight}
		m, err := r.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		x := make([]float32, 96000)
		for i := range x {
			x[i] = float32(.25 * math.Sin(2*math.Pi*hz*float64(i)/48000))
		}
		if !m.Process(x, x) {
			t.Fatal("process")
		}
		amplitude := func(at float64) float64 {
			var a, b float64
			for i, v := range x[48000:] {
				s, c := math.Sincos(2 * math.Pi * at * float64(i) / 48000)
				a += s * float64(v)
				b += c * float64(v)
			}
			return math.Hypot(a, b) / 24000
		}
		if hz == 5000 {
			return 20 * math.Log10(amplitude(3000)/amplitude(5000))
		}
		return amplitude(hz)
	}
	a, b := render(5000, 0, false), render(5000, 0, true)
	t.Logf("5 kHz input, 3 kHz fold %.2f → %.2f dBc", a, b)
	if !(b < a-30) {
		t.Fatal("alias rejection")
	}
	for _, hq := range []bool{false, true} {
		if !(render(40, 120, hq) < .5*render(40, 0, hq)) {
			t.Fatal("low cut", hq)
		}
	}
}

func TestDriveSynchronizedGains(t *testing.T) {
	for _, mode := range []string{"wet", "bypass", "stage"} {
		r := identityRig(t, "")
		r.Drive2x = true
		if mode == "stage" {
			r.Blocks[0].OutDB = -12
		}
		m, err := r.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetBypass(mode == "bypass")
		set := func(in int) {
			if mode == "stage" {
				s := m.Settings()
				s.Blocks[0].OutDB = -in
				err = m.UpdateEffectsAndGains(s, in, 0)
			} else {
				err = m.SetGainTarget(in, -in)
			}
			if err != nil {
				t.Fatal(err)
			}
		}
		set(12)
		m.SetMuted(false)
		var x, y [512]float32
		for i := range x {
			x[i] = .7
		}
		if !m.Process(y[:], x[:]) {
			t.Fatal("prime")
		}
		for i, n := range []int{512, 17, 123, 512} {
			set([]int{-12, 12, 0, -12}[i])
			if !m.Process(y[:n], x[:n]) {
				t.Fatal("render")
			}
			for j, v := range y[:n] {
				if math.Abs(float64(v)-.7) > 1e-5 {
					t.Errorf("%s step %d sample %d: %g", mode, i, j, v)
					break
				}
			}
		}
	}
}

func TestDriveTightMixHistory(t *testing.T) {
	for _, hq := range []bool{false, true} {
		r := identityRig(t, "")
		r.Drive2x = hq
		r.FX.Drive = Drive{Enabled: true, GainDB: 30, ToneHz: 5000, TightHz: 60, Mix: 100}
		m, err := r.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		x, y := make([]float32, 8192), make([]float32, 8192)
		for i := range x {
			x[i] = .25
		}
		if !m.Process(y, x) {
			t.Fatal("prime")
		}
		e := m.Settings()
		e.FX.Drive.Mix = 99
		e.FX.Drive.TightHz = 70
		if err := m.UpdateLiveEffects(e); err != nil {
			t.Fatal(err)
		}
		if !m.Process(y, x) || slices.Max(y) > .00251 || slices.Min(y) < -1e-5 || math.Abs(float64(y[512])-.0025) > 1e-5 {
			t.Errorf("2x=%t peak %g min %g", hq, slices.Max(y), slices.Min(y))
		}
	}
}

func TestDriveStereoRamp(t *testing.T) {
	for _, merged := range []bool{false, true} {
		s := stage{input: 1, correction: 1, merged: merged, ir: newFIR([]float32{.5}), second: &irChannel{ir: newFIR([]float32{.5})}}
		s.ramp.in.delay, s.ramp.out.delay = new(gainDelay), new(gainDelay)
		var a blockParams
		var x, y, dry [73]float32
		for i, gain := range []float32{1, .5, .25, 1, 1, 1, 1, 1} {
			a.in, a.out = gain, gain
			s.ramp.set(&a, 1, i > 0)
			for j := range x {
				x[j], y[j] = .5, .5
			}
			if !s.processWet(x[:], y[:], dry[:], &a) || x != y {
				t.Fatal("different gain histories", i, merged)
			}
			if i == 1 && (x[47] != .25 || x[48] >= .25) {
				t.Fatal("late gain", x[47], x[48])
			}
		}
	}
}

func TestDriveStageBlend(t *testing.T) {
	for _, bypass := range []bool{false, true} {
		r := identityRig(t, "")
		r.Drive2x = true
		if bypass {
			r.Blocks[0].OutDB = -12
		} else {
			r.Blocks[0].InDB = -12
		}
		m, err := r.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetGains(0, 12)
		m.SetMuted(false)
		var x, y [512]float32
		for i := range x {
			x[i] = .7
		}
		if !m.Process(y[:], x[:]) {
			t.Fatal("prime")
		}
		e := m.Settings()
		if bypass {
			e.Blocks[0].Bypass = true
		} else {
			e.Blocks[0].Mix = 0
		}
		if err = m.UpdateEffectsAndGains(e, 0, 0); err != nil {
			t.Fatal(err)
		}
		if !m.Process(y[:17], x[:17]) || !m.Process(y[17:], x[17:]) || slices.Max(y[:]) > .9 || math.Abs(float64(y[47])-.7) > 1e-5 || y[511] != .7 {
			t.Fatal("unsynchronized blend", bypass, slices.Max(y[:]), y[47], y[511])
		}
	}
}
