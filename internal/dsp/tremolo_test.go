package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestTremoloStereo(t *testing.T) {
	d := Tremolo{Enabled: true, Rate: 10, Depth: 80}
	render := func(step int, stereoPost bool) []float32 {
		m := fxProcessor(t, FX{Tremolo: d, Chorus: Chorus{Enabled: stereoPost, Rate: 1}})
		if m.WarmupSamples() != 0 {
			t.Fatal("extra warmup")
		}
		l, r := make([]float32, 4801), make([]float32, 4801)
		for i := range l {
			l[i] = .5
		}
		for i := 0; i < len(l); i += step {
			end := min(i+step, len(l))
			if ok, muted := m.ProcessStereoGeneration(l[i:end], r[i:end], l[i:end], m.Generation()); !ok || muted {
				t.Fatal(i)
			}
		}
		if !slices.Equal(l, r) || l[0] != .5 || l[1200] != .3 || l[2400] != .1 || l[4800] != .5 {
			t.Fatal("stereo or envelope", l[0], l[1200], l[2400], l[4800])
		}
		if got := m.TakeFXPeaks().Tremolo; got.Input != .5 || got.Output != .5 {
			t.Fatal(got)
		}
		// Move near the trough so a missing phase reset is audible.
		if !m.Process(make([]float32, 2399), nil) {
			t.Fatal("advance")
		}
		m.SetMuted(true)
		m.SetMuted(false)
		x := []float32{.5}
		if !m.Process(x, x) || x[0] != .5 {
			t.Fatal("mute reset")
		}
		return l
	}
	if !slices.Equal(render(13, false), render(512, true)) {
		t.Fatal("partition or routing")
	}
	for _, bad := range []Tremolo{{Rate: math.NaN()}, {Rate: 16}, {Rate: .09}, {Rate: 1, Depth: 101}, {Rate: 1, Shape: -1}} {
		if (FX{Tremolo: bad}).Validate() == nil {
			t.Fatal(bad)
		}
	}
}

func TestTremoloLive(t *testing.T) {
	var s tremoloState
	d := Tremolo{Enabled: true, Rate: 5, Depth: 100, Shape: 100}
	var l, r [128]float32
	var peaks Peaks
	var prev float32
	for i := range 100 {
		for j := range l {
			l[j], r[j] = .25, -.5
		}
		if i == 21 {
			d.Rate = 15
			d.Shape = 0
		}
		if i == 75 {
			d.Enabled = false
		}
		s.process(l[:], r[:], d, true, &peaks)
		for j, v := range l {
			// At 15 Hz even the rounded pulse and 5 ms fades stay below
			// one percent of full scale per sample at this input level.
			if (i != 0 || j != 0) && math.Abs(float64(v-prev)) > .01 {
				t.Fatal("discontinuity", i, j, prev, v)
			}
			prev = v
			if !(v >= 0 && v <= .25) || r[j] != -2*v || i > 76 && v != .25 {
				t.Fatal(i, j, v, r[j])
			}
		}
	}
	d.Enabled = true
	if n := testing.AllocsPerRun(100, func() { s.process(l[:], r[:], d, true, &peaks) }); n != 0 {
		t.Fatal(n)
	}
}
