package dsp

import (
	"math"
	"testing"
)

func TestFXPeaksSignalPath(t *testing.T) {
	for _, pre := range []bool{true, false} {
		m := mixerRig(t, Mixer{Right: Lane{Pan: 100, Solo: true}}, false)
		v := m.Settings()
		v.FX = FX{
			Compressor: Compressor{Enabled: true, Threshold: 0, Ratio: 1, Attack: 1, Release: 10, Makeup: 6},
			Delay:      Delay{Enabled: true, Pre: pre, TimeMS: 10, Mix: .5},
			Chorus:     Chorus{Enabled: true, Rate: 1, Mix: .75},
		}
		if err := m.UpdateEffects(v); err != nil {
			t.Fatal(err)
		}
		var left, right [32]float32
		left[0] = -.25
		if ok, _ := m.ProcessStereoGeneration(left[:], right[:], left[:], 0); !ok {
			t.Fatal("fault")
		}
		peak := m.TakeFXPeaks()
		gain := float32(.25 * math.Pow(10, 6.0/20))
		if peak.Compressor != (Peaks{Input: .25, Output: gain}) {
			t.Fatal(peak)
		}
		d, c := gain/4, gain
		if pre {
			d, c = gain, gain/2
		}
		if peak.Delay != (Peaks{Input: d, Output: d / 2}) || peak.Chorus != (Peaks{Input: c, Output: c / 4}) || left[0] != 0 || right[0] != -gain/8 {
			t.Fatal(pre, peak, left[0], right[0])
		}
		if m.TakeFXPeaks().FXPeaks != (FXPeaks{}) {
			t.Fatal("did not drain")
		}
	}
}

func TestFXPeaksIntervals(t *testing.T) {
	m := fxProcessor(t, FX{Delay: Delay{Enabled: true, TimeMS: 1, Mix: 1}})
	var x [48]float32
	x[0] = -.75
	m.Process(x[:], x[:])
	x[0] = .25
	m.Process(x[:], x[:])
	if got := m.TakeFXPeaks().FXPeaks; got != (FXPeaks{Delay: Peaks{Input: .75, Output: .75}}) {
		t.Fatal(got)
	}
	for _, mode := range []string{"mute", "bypass", "tuner"} {
		m.SetMuted(mode == "mute")
		m.SetBypass(mode == "bypass")
		if mode == "tuner" {
			m.ToggleTuner()
		}
		x[0] = 1
		if !m.Process(x[:], x[:]) || m.TakeFXPeaks().FXPeaks != (FXPeaks{}) {
			t.Fatal(mode)
		}
	}
}

func TestFXPeaksConcurrent(t *testing.T) {
	f := FX{}.WithDefaults()
	f.Chorus.Enabled, f.Delay.Enabled, f.Compressor.Enabled = true, true, true
	m := fxProcessor(t, f)
	var x, y [128]float32
	run := func() {
		x[0] = -.5
		if ok, _ := m.ProcessStereoGeneration(x[:], y[:], x[:], 0); !ok {
			panic("fault")
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatal(n)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			run()
		}
	}()
	for {
		p := m.TakeFXPeaks()
		if p.Compressor.Input != 0 && p.Compressor.Input < .5 {
			t.Fatal(p)
		}
		select {
		case <-done:
			return
		default:
		}
	}
}

func TestFXPeaksPositionChange(t *testing.T) {
	m := fxProcessor(t, FX{Delay: Delay{Enabled: true, TimeMS: 1, Mix: .5}})
	sample := func(v float32) {
		x := []float32{v}
		if !m.Process(x, x) {
			t.Fatal("fault")
		}
	}
	sample(.9)
	cached := m.TakeFXPeaks()
	sample(.9)
	edit := m.Settings()
	edit.FX.Delay.Pre = true
	if err := m.UpdateLiveEffects(edit); err != nil {
		t.Fatal(err)
	}
	sample(.1)
	if cached.Delay.Input != .9 || cached.Current(&m.Controls).Delay.Input != 0 {
		t.Fatal("UI reused the old position")
	}
	if got := m.TakeFXPeaks().Delay.Input; got != .1 {
		t.Fatal("stale POST peak", got)
	}
	sample(.8)
	for _, on := range []bool{false, true} {
		edit.FX.Delay.Enabled = on
		if err := m.UpdateLiveEffects(edit); err != nil {
			t.Fatal(err)
		}
	}
	if got := m.TakeFXPeaks().Delay.Input; got != 0 {
		t.Fatal("peak survived disable", got)
	}
}
