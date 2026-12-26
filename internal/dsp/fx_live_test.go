package dsp

import (
	"slices"
	"testing"
)

// A constant input and zero feedback make every filled tap identical to dry.
// The mix should preserve unity, to a few float32 rounding steps.
func TestLiveFXRefill(t *testing.T) {
	for _, mode := range []string{"delay", "pre", "move", "move-to-pre", "bypass", "tuner", "chorus", "retime", "cancel", "sync"} {
		t.Run(mode, func(t *testing.T) {
			render := func(size int) []float32 {
				fx := FX{Delay: Delay{Enabled: true, TimeMS: 350, Mix: 1, Pre: mode == "pre"}}
				old := FX{}
				switch mode {
				case "move-to-pre":
					old = fx
					fx.Delay.Pre = true
				case "move":
					old = fx
					old.Delay.Pre = true
				case "bypass", "tuner":
					old = fx
				case "retime", "sync":
					old = fx
					old.Delay.TimeMS = 10
				case "chorus":
					fx = FX{Chorus: Chorus{Enabled: true, Rate: 5, Depth: 100, Mix: 1}}
				}
				m := fxProcessor(t, old)
				play := func(n int) []float32 {
					x := make([]float32, n)
					for i := range x {
						x[i] = .25
					}
					for i := 0; i < n; i += size {
						b := x[i:min(i+size, n)]
						if !m.Process(b, b) {
							t.Fatal("fault")
						}
					}
					return x
				}
				edit := func(f FX) {
					v := m.Settings()
					v.FX = f
					if err := m.UpdateLiveEffects(v); err != nil {
						t.Fatal(err)
					}
				}
				if mode == "retime" || mode == "sync" {
					play(2400)
				} else {
					play(18000)
				}
				var out []float32
				switch mode {
				case "bypass":
					m.SetBypass(true)
					play(480)
					m.SetBypass(false)
				case "tuner":
					m.ToggleTuner()
					play(480)
					m.ToggleTuner()
				case "sync":
					m.SetDelayTempo(40)
					fx.Delay.Sync = "1/4"
					edit(fx)
				case "cancel":
					edit(fx)
					out = play(71)
					edit(FX{})
					out = append(out, play(90)...)
					fx.Delay.TimeMS = 5
					edit(fx)
				default:
					edit(fx)
				}
				out = append(out, play(fx.warmup(m.DelayTempo())+512)...)
				// The effect must actually engage, not permanently substitute dry.
				if !m.Process(make([]float32, 64), nil) {
					t.Fatal("fault")
				}
				var tail [1]float32
				if !m.Process(tail[:], nil) || tail[0] < .24999 {
					t.Fatal("missing wet tail", tail)
				}
				return out
			}
			x := render(512)
			if !slices.Equal(x, render(37)) {
				t.Fatal("block dependent")
			}
			for i, v := range x {
				if !(v >= .2499999 && v <= .2500001) {
					t.Fatalf("sample %d: %g", i, v)
				}
			}
		})
	}
}

func TestDelayFirstLiveRepeat(t *testing.T) {
	m := fxProcessor(t, FX{})
	if !m.Process(make([]float32, 128), nil) {
		t.Fatal("initial")
	}
	e := m.Settings()
	e.FX.Delay = Delay{Enabled: true, TimeMS: 10, Mix: 1}
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	x := make([]float32, 960)
	for i := range 480 {
		x[i] = .25
	}
	if !m.Process(x, x) {
		t.Fatal("fault")
	}
	for i, v := range x {
		want := float32(.25)
		if i >= 480 {
			want *= float32(min(i-479, fadeSamples)) / fadeSamples
		}
		if d := v - want; !(d >= -1e-7 && d <= 1e-7) {
			t.Fatal(i, v, want)
		}
	}
}

func TestLiveDelayEditsDuringRefill(t *testing.T) {
	for _, trails := range []bool{false, true} {
		var s delayState
		var buf, x [960]float32
		for i := range x {
			x[i] = .25
		}
		d := Delay{Enabled: true, Mix: 1, KeepDry: !trails, Trails: trails}
		if !s.process(x[:320], buf[:], d, 720, true, true) {
			t.Fatal("enable")
		}
		d = Delay{Enabled: !trails, Mix: 1}
		frames := 720
		if trails {
			frames = 48 // disabled settings must not change the outgoing tap
		}
		if !s.process(x[320:], buf[:], d, frames, d.Enabled, true) {
			t.Fatal("edit")
		}
		for i, v := range x[:720] {
			if v != .25 {
				t.Fatal("dry changed before first repeat", trails, i, v)
			}
		}
		if trails && x[959] != .5 {
			t.Fatal("lost pending echo", x[959])
		}
		if !trails && (x[720] != .25 || x[959] != .25) {
			t.Fatal("dry and wet ramps out of sync", x[720], x[959])
		}
	}
}

// A live delay can be switched off before even the first echo arrives.
// With Keep Dry + Trails, the pending repeat must retain the outgoing
// Mix, just as it would if the switch happened one frame later.
func TestLiveDelayPendingTrail(t *testing.T) {
	for _, pre := range []bool{false, true} {
		for _, block := range []int{1, 37, 512} {
			m := fxProcessor(t, FX{})
			if !m.Process(make([]float32, 128), nil) {
				t.Fatal("prime")
			}
			e := m.Settings()
			e.FX.Delay = Delay{Enabled: true, KeepDry: true, Trails: true, Pre: pre, TimeMS: 10, Mix: .5}
			if err := m.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
			x := make([]float32, 1440)
			x[0], x[200] = .5, .125
			if !m.Process(x[:120], x[:120]) {
				t.Fatal("enable")
			}
			e.FX.Delay = Delay{TimeMS: 1, Mix: 1}
			if err := m.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
			for part := range slices.Chunk(x[120:], block) {
				if !m.Process(part, part) {
					t.Fatal("tail")
				}
			}
			if x[480] != .25 || x[680] != 0 {
				t.Fatalf("pre=%t block=%d first echo=%g new echo=%g", pre, block, x[480], x[680])
			}
		}
	}
}
