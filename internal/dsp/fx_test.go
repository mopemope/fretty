package dsp

import (
	"math"
	"slices"
	"testing"
)

func fxProcessor(t *testing.T, fx FX) *Mono {
	t.Helper()
	m, err := (Rig{FX: fx, Blocks: []Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Bypass: true, Mix: 1}}}).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	return m
}

func TestDigitalDelay(t *testing.T) {
	for _, tc := range []struct {
		sync        string
		bpm, frames int
	}{{"", 120, 480}, {"1/8.", 120, 18000}, {"1/4", 40, 72000}, {"1/16", 240, 3000}, {"1/8", 100, 14400}} {
		m := fxProcessor(t, FX{Delay: Delay{Enabled: true, TimeMS: 10, Sync: tc.sync, Feedback: .5, Mix: .5}})
		m.SetDelayTempo(tc.bpm)
		x := make([]float32, tc.frames*2+1)
		x[0] = 1
		if !m.Process(x, x) {
			t.Fatal("fault")
		}
		for i, v := range x {
			want := float32(0)
			switch i {
			case 0, tc.frames:
				want = .5
			case 2 * tc.frames:
				want = .25
			}
			if v != want {
				t.Fatalf("%+v sample %d: %g want %g", tc, i, v, want)
			}
		}
	}
}

func TestCompressorResponse(t *testing.T) {
	m := fxProcessor(t, FX{Compressor: Compressor{Enabled: true, Threshold: -20, Ratio: 2, Attack: 1, Release: 10, Makeup: 3}})
	x := make([]float32, 12000)
	for i := range x {
		x[i] = 1
		if i >= 2000 {
			x[i] = .01
		}
	}
	if !m.Process(x, x) {
		t.Fatal("fault")
	}
	// 20 dB above threshold with 2:1 ratio gives -10 dB plus makeup.
	// Allow 0.001 dB for float32 rounding and the release asymptote.
	if x[0] <= x[1999] || math.Abs(20*math.Log10(float64(x[1999]))+7) > .001 || x[2000] >= x[11999] || math.Abs(20*math.Log10(float64(x[11999]))+37) > .001 {
		t.Fatal(x[0], x[1999], x[2000], x[11999])
	}
}

func TestFXBlockBoundaries(t *testing.T) {
	fx := FX{Compressor: Compressor{Enabled: true, Threshold: -18, Ratio: 3, Attack: 5, Release: 80}, Chorus: Chorus{Enabled: true, Rate: 1.5, Depth: 60, Mix: .4}, Delay: Delay{Enabled: true, TimeMS: 15, Feedback: .6, Mix: .3}}
	a, b := fxProcessor(t, fx), fxProcessor(t, fx)
	x := tone(12000)
	clear(x[5000:])
	y := slices.Clone(x)
	if !a.Process(x, x) {
		t.Fatal("whole")
	}
	for lenLeft := y; len(lenLeft) > 0; {
		n := min(73, len(lenLeft))
		if !b.Process(lenLeft[:n], lenLeft[:n]) {
			t.Fatal("split")
		}
		lenLeft = lenLeft[n:]
	}
	if !slices.Equal(x, y) {
		t.Fatal("split changed output")
	}
	if allocs := testing.AllocsPerRun(100, func() { a.Process(x[:128], y[:128]) }); allocs != 0 {
		t.Fatal(allocs)
	}
}

func TestFXHistoryReset(t *testing.T) {
	for _, mode := range []string{"mute", "bypass", "tuner", "disable"} {
		t.Run(mode, func(t *testing.T) {
			fx := FX{Delay: Delay{Enabled: true, TimeMS: 20, Feedback: .7, Mix: .5}, Chorus: Chorus{Enabled: true, Rate: 1, Depth: 0, Mix: .5}}
			m := fxProcessor(t, fx)
			play := func(n int, src []float32) []float32 {
				x := make([]float32, n)
				if !m.Process(x, src) {
					t.Fatal("fault")
				}
				return x
			}
			play(1, []float32{1})
			for _, off := range []bool{true, false} {
				switch mode {
				case "mute":
					m.SetMuted(off)
				case "bypass":
					m.SetBypass(off)
				case "tuner":
					m.ToggleTuner()
				case "disable":
					e := m.Settings()
					e.FX = fx
					if off {
						e.FX = FX{}
					}
					if err := m.UpdateLiveEffects(e); err != nil {
						t.Fatal(err)
					}
				}
				if off {
					play(fadeSamples, nil)
				}
			}
			for i, v := range play(2400, nil) {
				if v != 0 {
					t.Fatal("stale sample", i, v)
				}
			}
		})
	}
}

func TestChorusTapAndStereo(t *testing.T) {
	for _, depth := range []int{0, 75} {
		m := mixerRig(t, Mixer{Left: Lane{Pan: -100, Solo: true}, Right: Lane{Pan: 100, Solo: true, Invert: true}}, false)
		v := m.Settings()
		v.FX.Chorus = Chorus{Enabled: true, Rate: 1, Depth: depth, Mix: 1}
		v.FX.Delay = Delay{Enabled: true, TimeMS: 1, Mix: 1}
		if err := m.UpdateEffects(v); err != nil {
			t.Fatal(err)
		}
		x, y := make([]float32, 14000), make([]float32, 14000)
		// One quarter cycle into the 1 Hz LFO, the tap is at its positive peak.
		x[12000-576-depth*384/100] = .5
		if ok, _ := m.ProcessStereoGeneration(x, y, x, 0); !ok {
			t.Fatal("fault")
		}
		if x[12048] != .5 || y[12048] != -.5 {
			t.Fatal(depth, x[12048], y[12048])
		}
		for i, v := range x {
			if v != -y[i] {
				t.Fatal("channel crosstalk", i)
			}
		}
	}
}

func TestFXRouting(t *testing.T) {
	run := func(d Delay, in []float32) []float32 {
		m, err := (Rig{FX: FX{Delay: d}, Blocks: []Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1}}}).Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		out := make([]float32, len(in))
		if !m.Process(out, in) {
			t.Fatal("fault")
		}
		return out
	}
	dry := tone(2048)
	d := Delay{Enabled: true, TimeMS: 1, Mix: .5}
	delayed := func(src []float32) []float32 {
		dst := make([]float32, len(src))
		for i, v := range src {
			dst[i] = v * .5
			if i >= 48 {
				dst[i] += src[i-48] * .5
			}
		}
		return dst
	}
	post := run(d, dry)
	d.Pre = true
	pre := run(d, dry)
	if slices.Equal(pre, post) || !slices.Equal(post, delayed(run(Delay{}, dry))) || !slices.Equal(pre, run(Delay{}, delayed(dry))) {
		t.Fatal("unexpected delay position")
	}
}

func TestFXValidation(t *testing.T) {
	m := fxProcessor(t, FX{})
	old := m.Settings()
	for _, bad := range []func(*FX){
		func(f *FX) { f.Delay.TimeMS = 1501 }, func(f *FX) { f.Delay.Sync = "bad" }, func(f *FX) { f.Delay.Feedback = 1 }, func(f *FX) { f.Delay.Mix = float32(math.NaN()) },
		func(f *FX) { f.Chorus.Rate = math.NaN() }, func(f *FX) { f.Chorus.Depth = 101 }, func(f *FX) { f.Chorus.Mix = -1 },
		func(f *FX) { f.Compressor.Ratio = 0 }, func(f *FX) { f.Compressor.Release = 0 }, func(f *FX) { f.Compressor.Makeup = 13 },
	} {
		v := old
		v.FX = v.FX.WithDefaults()
		bad(&v.FX)
		if m.UpdateLiveEffects(v) == nil || m.Settings() != old {
			t.Fatalf("accepted invalid FX %+v", v.FX)
		}
	}
}

func TestDelayLiveEdits(t *testing.T) {
	render := func(block int) []float32 {
		m := fxProcessor(t, FX{Delay: Delay{Enabled: true, TimeMS: 10, Feedback: .4, Mix: .5}})
		x := tone(4800)
		start := 0
		// Disable 37 samples before a tap fade completes, so only the
		// smaller block ends exactly on the transition boundary.
		for _, step := range []struct{ end, ms int }{{1024, 10}, {1111, 12}, {1400, 14}, {1467, 15}, {4800, 0}} {
			v := m.Settings()
			if step.ms == 0 {
				v.FX.Delay.Enabled = false
			} else {
				v.FX.Delay.TimeMS = step.ms
			}
			if err := m.UpdateLiveEffects(v); err != nil {
				t.Fatal(err)
			}
			for start < step.end {
				end := min(step.end, start+block)
				if !m.Process(x[start:end], x[start:end]) {
					t.Fatal("fault")
				}
				start = end
			}
		}
		return x
	}
	if !slices.Equal(render(512), render(37)) {
		t.Fatal("delay tap transition depends on block size")
	}
}

func TestPreDelayBypassBoundary(t *testing.T) {
	for _, ms := range []int{5, 6} {
		for _, split := range []int{239, 240, 512} {
			m := fxProcessor(t, FX{Delay: Delay{Enabled: true, Pre: true, TimeMS: ms, Mix: 1}})
			taps := make([]float32, 301)
			taps[300] = 1
			m.chain.stages[0].model = nil
			m.chain.stages[0].ir = newFIR(taps)
			e := m.Settings()
			e.Blocks[0].Bypass = false
			if err := m.UpdateEffects(e); err != nil {
				t.Fatal(err)
			}
			x := make([]float32, 512)
			if !m.Process(x[:1], []float32{1}) {
				t.Fatal("impulse")
			}
			m.SetBypass(true)
			if !m.Process(x[:split], nil) || !m.Process(x[split:], nil) {
				t.Fatal("bypass")
			}
			m.SetBypass(false)
			if !m.Process(x, nil) {
				t.Fatal("return")
			}
			for i, v := range x {
				if v != 0 {
					t.Fatal("echo reached IR during dry bypass", ms, split, i, v)
				}
			}
		}
	}
}

type impulseSpy struct{ heard bool }

func (s *impulseSpy) Process(in, out []float32) {
	for _, v := range in {
		if v != 0 {
			s.heard = true
		}
	}
	copy(out, in)
}

func TestFXProbe(t *testing.T) {
	m := fxProcessor(t, FX{Delay: Delay{Enabled: true, Pre: true, TimeMS: 350, Mix: 1}, Chorus: Chorus{Enabled: true, Rate: 1, Depth: 50, Mix: 1}})
	spy := &impulseSpy{}
	m.chain.stages[0].model = spy
	e := m.Settings()
	e.Blocks[0].Bypass = false
	if err := m.UpdateEffects(e); err != nil {
		t.Fatal(err)
	}
	if !m.ProbeRig() || !spy.heard {
		t.Fatal("probe missed delayed impulse")
	}
}

func TestGainReductionMeter(t *testing.T) {
	m := fxProcessor(t, FX{Compressor: Compressor{Enabled: true, Threshold: -20, Ratio: 2, Attack: 1, Release: 10, Makeup: 6}})
	loud := make([]float32, 2400)
	for i := range loud {
		loud[i] = 1
	}
	quiet := make([]float32, 9600)
	// 20 dB above threshold at 2:1 removes 10 dB before makeup.
	// Allow 0.001 dB for float32 conversion and envelope convergence.
	m.Process(make([]float32, len(loud)), loud)
	m.Process(quiet, quiet)
	if got := m.TakeGainReductionDB(); math.Abs(got-10) > .001 || m.TakeGainReductionDB() != 0 {
		t.Fatal(got)
	}
	m.SetMuted(true)
	m.Process(quiet[:len(loud)], loud)
	if m.TakeGainReductionDB() != 0 {
		t.Fatal("muted")
	}
	m.SetMuted(false)
	out := make([]float32, len(loud))
	if n := testing.AllocsPerRun(20, func() { m.Process(out, loud); m.TakeGainReductionDB() }); n != 0 {
		t.Fatal(n)
	}
}

func TestConcurrentReductionMeter(t *testing.T) {
	var c Controls
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 5000 {
			c.publishReduction(.5)
		}
		c.publishReduction(.9)
	}()
	peak := 0.
	for range 5000 {
		peak = max(peak, c.TakeGainReductionDB())
	}
	<-done
	peak = max(peak, c.TakeGainReductionDB())
	if math.Abs(peak-20) > 1e-9 {
		t.Fatal("lost peak", peak)
	}
}

// Switching to a bypassed A/B side must sound like turning the old side
// off. Only the outgoing effect contributes during the fade.
func TestFXBypassDuringAB(t *testing.T) {
	for _, tc := range []struct {
		name        string
		active, off FX
	}{
		{"Compressor", FX{Compressor: Compressor{Enabled: true, Ratio: 1, Attack: 1, Release: 10}}, FX{Compressor: Compressor{Ratio: 1, Attack: 1, Release: 10, Makeup: 12}}},
		{"Detector", FX{Compressor: Compressor{Enabled: true, Threshold: -24, Ratio: 4, Attack: 2, Release: 10}}, FX{Compressor: Compressor{Ratio: 1, Attack: 1, Release: 10}}},
		{"Delay", FX{Delay: Delay{Enabled: true, TimeMS: 1, Mix: .8}}, FX{Delay: Delay{TimeMS: 5, Feedback: .95}}},
		{"Chorus", FX{Chorus: Chorus{Enabled: true, Rate: 2, Depth: 80, Mix: .6}}, FX{Chorus: Chorus{Enabled: false, Rate: .1, Depth: 0, Mix: 0}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			render := func(off FX, block int) []float32 {
				m := fxProcessor(t, tc.active)
				in := tone(4096 + fadeSamples + 1)
				if tc.name == "Compressor" {
					// A unity-ratio compressor and dry path should pass this exactly.
					for i := range in {
						in[i] = .25
					}
				}
				if !m.Process(in[:4096], in[:4096]) {
					t.Fatal("warmup")
				}
				v := m.Settings()
				v.FX = off
				if err := m.UpdateLiveEffects(v); err != nil {
					t.Fatal(err)
				}
				out := in[4096:]
				for start := 0; start < len(out); start += block {
					x := out[start:min(start+block, len(out))]
					if !m.Process(x, x) {
						t.Fatal("fade")
					}
				}
				return out
			}
			unchanged := tc.active
			unchanged.Compressor.Enabled, unchanged.Delay.Enabled, unchanged.Chorus.Enabled = false, false, false
			want := render(unchanged, fadeSamples+1)
			if tc.name == "Compressor" {
				for i, x := range want {
					if x != .25 {
						t.Fatalf("unity bypass sample %d: got %g want 0.25", i, x)
					}
				}
			}
			for _, block := range []int{fadeSamples + 1, 37, 1} {
				got := render(tc.off, block)
				for i, x := range got {
					if x != want[i] {
						t.Fatalf("block %d sample %d: got %g want %g", block, i, x, want[i])
					}
				}
			}
		})
	}
}
