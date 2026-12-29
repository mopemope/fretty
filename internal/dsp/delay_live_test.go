package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestDelayDamping(t *testing.T) {
	for _, pre := range []bool{false, true} {
		d := Delay{Enabled: true, TimeMS: 10, Feedback: .5, Mix: 1, KeepDry: true, Trails: true, Damping: 100, Pre: pre}
		render := func(n int) []float32 {
			m := fxProcessor(t, FX{Delay: d})
			x := make([]float32, 2500)
			x[0] = 1
			for i := 0; i < len(x); i += n {
				y := x[i:min(i+n, len(x))]
				if !m.Process(y, y) {
					t.Fatal("render")
				}
			}
			var silence [128]float32
			if alloc := testing.AllocsPerRun(100, func() { m.Process(silence[:], nil) }); alloc != 0 {
				t.Fatal(alloc)
			}
			return x
		}
		got := render(512)
		if !slices.Equal(got, render(17)) || got[480] != .05 || got[481] != .0475 || got[960] != .00125 {
			t.Fatal("filter or partition", pre, got[480], got[481], got[960])
		}
		m := fxProcessor(t, FX{Delay: d})
		x := make([]float32, 481)
		x[0] = 1
		if !m.Process(x, x) || x[0] != 1 {
			t.Fatal("dry")
		}
		m.SetMuted(true)
		m.SetMuted(false)
		clear(x)
		if !m.Process(x, x) || slices.Max(x) != 0 || slices.Min(x) != 0 {
			t.Fatal("stale filter")
		}
	}
	for _, percent := range []int{-1, 101} {
		if (FX{Delay: Delay{TimeMS: 10, Damping: percent}}).Validate() == nil {
			t.Fatal(percent)
		}
	}
}

func TestQuickSwitchReleaseKeepDryBeforeFirstRepeat(t *testing.T) {
	for _, keepQuick := range []bool{false, true} {
		m := fxProcessor(t, FX{Delay: Delay{Enabled: true, TimeMS: MaxDelayMS, Mix: 1, KeepDry: true, QuickSwitch: true}})
		if m.SwitchWarmupSamples() != 0 {
			t.Fatal("unexpected delay warmup")
		}
		// The fade finishes long before the first repeat. A scene can now
		// turn off Keep Dry and may also clear Quick switch.
		x := make([]float32, maxDelayFrames+fadeSamples)
		for i := range x {
			x[i] = .25
		}
		if !m.Process(x[:1024], x[:1024]) {
			t.Fatal("fade")
		}
		edit := m.Settings()
		edit.FX.Delay.KeepDry, edit.FX.Delay.QuickSwitch = false, keepQuick
		if err := m.UpdateLiveEffects(edit); err != nil {
			t.Fatal(err)
		}
		if !m.Process(x[1024:], x[1024:]) {
			t.Fatal("scene")
		}
		for i, v := range x {
			if math.Abs(float64(v)-.25) > 1e-6 {
				t.Fatalf("sample %d: %g, want uninterrupted dry to wet crossfade", i, v)
			}
		}
		if !m.Process(x[:1], nil) || x[0] != .25 {
			t.Fatal("did not reach wet-only output")
		}
	}
}

func TestDelayKeepDry(t *testing.T) {
	for _, pre := range []bool{false, true} {
		for _, mix := range []float32{.25, 1} {
			m := fxProcessor(t, FX{})
			x := make([]float32, 350*48+1)
			for i := range x {
				x[i] = .125
			}
			if !m.Process(x[:128], x[:128]) {
				t.Fatal("initial")
			}
			e := m.Settings()
			e.FX.Delay = Delay{Enabled: true, Pre: pre, TimeMS: 350, Mix: mix, KeepDry: true}
			if err := m.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
			if !m.Process(x, x) {
				t.Fatal("enable")
			}
			for i, v := range x[:350*48] {
				if v != .125 {
					t.Fatalf("pre=%t mix=%g sample %d: %g", pre, mix, i, v)
				}
			}
			if v := x[350*48]; v != .125*(1+mix) {
				t.Fatal("first repeat", v)
			}
			e.FX.Delay.KeepDry = false
			if err := m.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
			if !m.Process(x[:fadeSamples], x[:fadeSamples]) {
				t.Fatal("change")
			}
			if x[0] <= .125 || x[fadeSamples-1] != .125 {
				t.Fatal("dry ramp", x[0], x[fadeSamples-1])
			}
		}
	}
}

func TestDelayTrails(t *testing.T) {
	for _, pre := range []bool{false, true} {
		for _, block := range []int{1, 73, 512} {
			d := Delay{Enabled: true, TimeMS: 10, Feedback: .5, Mix: .5, Pre: pre, Trails: true}
			m := fxProcessor(t, FX{Delay: d})
			x := make([]float32, 480*30)
			x[0] = .5
			if !m.Process(x[:1], x[:1]) {
				t.Fatal("first")
			}
			e := m.Settings()
			e.FX.Delay = Delay{TimeMS: 1, Feedback: .95, Mix: 1}
			if err := m.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
			x[300] = .125 // a new note after switch-off must not repeat
			for i := 1; i < len(x); i += block {
				y := x[i:min(i+block, len(x))]
				if !m.Process(y, y) {
					t.Fatal("tail")
				}
			}
			for i, v := range x[:480*16] {
				want := float32(0)
				if i == 300 {
					want = .125
				} else if i%480 == 0 {
					want = .25 * float32(math.Pow(.5, float64(max(0, i/480-1))))
				}
				if v != want {
					t.Fatalf("pre=%t block=%d sample %d: %g want %g", pre, block, i, v, want)
				}
			}
			if m.chain.fx.pre.valid != 0 || m.chain.fx.post[0].valid != 0 {
				t.Fatal("tail never retired")
			}
		}
	}
}

func TestDelayTrailsInterrupted(t *testing.T) {
	for _, mode := range []string{"mute", "bypass", "tuner"} {
		m := fxProcessor(t, FX{Delay: Delay{Enabled: true, TimeMS: 20, Feedback: .9, Mix: .5, Trails: true}})
		if !m.Process(make([]float32, 1), []float32{1}) {
			t.Fatal("start")
		}
		e := m.Settings()
		e.FX.Delay.Enabled = false
		if err := m.UpdateLiveEffects(e); err != nil {
			t.Fatal(err)
		}
		if !m.Process(make([]float32, 128), nil) {
			t.Fatal("tail")
		}
		for _, off := range []bool{true, false} {
			switch mode {
			case "mute":
				m.SetMuted(off)
			case "bypass":
				m.SetBypass(off)
			case "tuner":
				m.ToggleTuner()
			}
			x := make([]float32, 2048)
			if !m.Process(x, nil) || !slices.Equal(x, make([]float32, len(x))) {
				t.Fatal(mode, off)
			}
		}
	}
}
