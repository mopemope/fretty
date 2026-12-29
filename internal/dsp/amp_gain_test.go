package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestAmpGainWet(t *testing.T) {
	// Compare the nonlinear output with the same model driven by a scaled
	// input. The optional trim belongs only to the wet side, before Mix.
	x := tone(1301)
	ref, err := LoadNAM("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	ref.SetMuted(false)
	ref.SetGains(6, -3)
	want := make([]float32, len(x))
	if !ref.Process(want, x) {
		t.Fatal("reference fault")
	}
	for _, mix := range []float32{0, .5, 1} {
		for _, bypass := range []bool{false, true} {
			r := Rig{Blocks: []Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: mix, Bypass: bypass, AmpGain: AmpGain{DB: 6, Compensate: true}}}}
			run := func(n int) []float32 {
				m, err := r.Prepare()
				if err != nil {
					t.Fatal(err)
				}
				m.SetMuted(false)
				out := make([]float32, len(x))
				for i := 0; i < len(x); i += n {
					end := min(i+n, len(x))
					if !m.Process(out[i:end], x[i:end]) {
						t.Fatal("process fault")
					}
				}
				return out
			}
			y := run(512)
			if !slices.Equal(y, run(17)) {
				t.Fatal("split")
			}
			for i, wet := range want {
				v := x[i]
				if !bypass {
					v = wet*mix + x[i]*(1-mix)
				}
				if v != y[i] {
					t.Fatal(i, mix, bypass, v, y[i])
				}
			}
		}
	}
}

func TestAmpGainSwitch(t *testing.T) {
	r := identityRig(t, "")
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	var x, y [17]float32
	for i := range x {
		x[i] = .25
	}
	step := func() {
		if !m.Process(y[:], x[:]) {
			t.Fatal("fault")
		}
		// Reciprocal gain changes must keep the linear model at unity, to
		// within a few float32 rounding steps during the simultaneous ramps.
		for _, v := range y {
			if math.Abs(float64(v)-.25) > 1e-7 {
				t.Fatal(v)
			}
		}
	}
	step()
	a := m.Settings()
	b := a
	b.Blocks[0].AmpGain = AmpGain{DB: 12}
	done := make(chan error, 1)
	go func() {
		for range 500 {
			if err := m.UpdateEffectsAndGains(b, 0, -12); err != nil {
				done <- err
				return
			}
			if err := m.UpdateEffectsAndGains(a, 0, 0); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	for range 2000 {
		step()
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if err := m.UpdateEffectsAndGains(b, 0, -12); err != nil {
		t.Fatal(err)
	}
	if n := testing.AllocsPerRun(100, step); n != 0 {
		t.Fatal(n)
	}
	m.SetGainTarget(-2, -10)
	if err := m.UpdateEffects(b); err != nil {
		t.Fatal(err)
	}
	if in, out := m.GainTargets(); in != -2 || out != -10 {
		t.Fatal(in, out)
	}
	for range 20 {
		step()
	}
}

func TestAmpGainLimits(t *testing.T) {
	r := identityRig(t, "", "")
	r.Blocks[0].Role = "pedal"
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	for _, bad := range []struct {
		i int
		g AmpGain
	}{{0, AmpGain{DB: 1}}, {1, AmpGain{DB: -13}}, {1, AmpGain{OtherDB: 13}}} {
		e := m.Settings()
		e.Blocks[bad.i].AmpGain = bad.g
		if m.UpdateEffects(e) == nil {
			t.Fatal(bad)
		}
		r.Blocks[bad.i].AmpGain = bad.g
		if _, err := r.Prepare(); err == nil {
			t.Fatal(bad)
		}
		r.Blocks[bad.i].AmpGain = AmpGain{}
	}
}

// Both A and B have unity net gain. The muted callback has seen only A.
// Combining A's drive with B's output would transiently add 24 dB.
func TestAmpGainUnmuteBeforeCallback(t *testing.T) {
	r := identityRig(t, "")
	r.Blocks[0].AmpGain.DB = 12
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetGains(0, -12)
	x := []float32{.25}
	y := make([]float32, 1)
	if !m.Process(y, x) || y[0] != 0 {
		t.Fatal(y)
	}
	e := m.Settings()
	e.Blocks[0].AmpGain.DB = -12
	if err := m.UpdateEffectsAndGains(e, 0, 12); err != nil {
		t.Fatal(err)
	}
	// An unrelated settings update must preserve the pending reset.
	e.Gate.Threshold--
	if err := m.UpdateEffects(e); err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	for i := range fadeSamples {
		if !m.Process(y, x) || math.Abs(float64(y[0])-.25) > 1e-7 {
			t.Fatalf("frame %d expected unity, input %.3f output %.3f", i, x[0], y[0])
		}
	}
}

// Switch reciprocal drive and OUTPUT gains on a primed identity NAM,
// then advance the specified number of frames into the switch.
func switchAmpGains(t *testing.T, start, frames int) *Mono {
	t.Helper()
	r := identityRig(t, "")
	r.Blocks[0].AmpGain.DB = start
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetGains(0, -start)
	m.SetMuted(false)
	var x [fadeSamples]float32
	if !m.Process(x[:1], nil) {
		t.Fatal("prime")
	}
	e := m.Settings()
	e.Blocks[0].AmpGain.DB = -start
	if err := m.UpdateEffectsAndGains(e, 0, start); err != nil {
		t.Fatal(err)
	}
	if frames > 0 && !m.Process(x[:frames], nil) {
		t.Fatal("switch")
	}
	return m
}

func TestAmpGainFirstLiveSwitch(t *testing.T) {
	// A and B have reciprocal drive and OUTPUT. Even if the switch
	// precedes the very first callback, they must start together.
	r := identityRig(t, "")
	r.Blocks[0].AmpGain.DB = -12
	for _, interrupted := range []bool{false, true} {
		m, err := r.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetGains(0, 12)
		play := m.BeginPlayback()
		m.SetMuted(false)
		e := m.Settings()
		e.Blocks[0].AmpGain.DB = 12
		if err := m.UpdateEffectsAndGains(e, 0, -12); err != nil {
			t.Fatal(err)
		}
		var left, right [fadeSamples]float32
		if interrupted {
			if ok, muted := play.ProcessStereoGeneration(left[:], right[:], nil, 0); !ok || !muted {
				t.Fatal("expected muted block")
			}
		}
		for i := range left {
			left[i] = .25
		}
		if ok, muted := m.ProcessStereoGeneration(left[:], right[:], left[:], 0); !ok || muted || left != right {
			t.Fatal("stereo render")
		}
		for i, x := range left {
			if math.Abs(float64(x)-.25) > 1e-7 {
				t.Fatalf("interrupted=%t frame %d: expected .25, got %g", interrupted, i, x)
			}
		}
	}
}

func TestAmpGainRetargetDuringSwitch(t *testing.T) {
	for _, adjustOutput := range []bool{true, false} {
		start := 11 // Leave room to turn the amp down to its -12 dB limit.
		if adjustOutput {
			start = -12
		}
		m := switchAmpGains(t, start, fadeSamples/2)
		e := m.Settings()
		var src, out [fadeSamples]float32
		for i := range src {
			src[i] = .25
		}
		// Halfway through reciprocal ramps, turn one gain down
		// by 1 dB. The other gain must follow the same clock.
		if adjustOutput {
			m.SetGainTarget(0, start-1)
		} else {
			e.Blocks[0].AmpGain.DB--
			if err := m.UpdateEffects(e); err != nil {
				t.Fatal(err)
			}
		}
		for i := 0; i < len(out); i += 17 {
			e.Gate.Threshold--
			if err := m.UpdateEffects(e); err != nil {
				t.Fatal(err)
			}
			if !m.Process(out[i:min(i+17, len(out))], src[:]) {
				t.Fatal("retarget")
			}
		}
		for i, x := range out {
			want := .25 * linear(-float64(i+1)/fadeSamples)
			if math.Abs(float64(x)-want) > 1e-7 {
				t.Fatalf("output=%t frame %d: got %g want %g, peak %g", adjustOutput, i, x, want, slices.Max(out[:]))
			}
		}
	}
}

func TestAmpGainMuteDuringSwitch(t *testing.T) {
	for _, frames := range []int{0, fadeSamples / 2} {
		for _, start := range []int{-12, 12} {
			m := switchAmpGains(t, start, frames)
			m.SetMuted(true)
			if start > 0 {
				m.SetGainTarget(0, start-1)
			} else {
				e := m.Settings()
				e.Blocks[0].AmpGain.DB--
				if err := m.UpdateEffects(e); err != nil {
					t.Fatal(err)
				}
			}
			m.SetMuted(false)
			x := []float32{.25}
			if !m.Process(x, x) || math.Abs(float64(x[0])-.25*linear(-1)) > 1e-7 {
				t.Errorf("start %d, %d frames before mute: expected -1 dB, got %g", start, frames, x[0])
			}
		}
	}
}
