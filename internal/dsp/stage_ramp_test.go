package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestStageRamp(t *testing.T) {
	// A 0.5 tap makes input, output and dry blend independently observable.
	rig := Rig{Blocks: []Block{cabWave(t, "cab", "cab", []float32{.5})}}
	render := func(step int) []float32 {
		m, err := rig.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		x := make([]float32, 1+3*fadeSamples)
		for i := range x {
			x[i] = .5
		}
		if !m.Process(x[:1], x[:1]) || x[0] != .25 {
			t.Fatal("prime")
		}
		e := m.Settings()
		b := &e.Blocks[0]
		for k := range 3 {
			switch k {
			case 0:
				b.OutDB = -12
			case 1:
				b.InDB = -6
			case 2:
				b.Mix = 0
			}
			if err := m.UpdateEffects(e); err != nil {
				t.Fatal(err)
			}
			start := 1 + k*fadeSamples
			for i := start; i < start+fadeSamples; i += step {
				block := x[i:min(i+step, start+fadeSamples)]
				if !m.Process(block, block) {
					t.Fatal("process")
				}
			}
		}
		return x
	}
	ref := render(512)
	for _, step := range []int{1, 17, 128} {
		if !slices.Equal(ref, render(step)) {
			t.Fatal("split", step)
		}
	}
	for k := range 3 {
		start := 1 + k*fadeSamples
		t.Logf("edit %d first step %.8f", k, ref[start]-ref[start-1])
		for i, v := range ref[start : start+fadeSamples] {
			f := float64(i+1) / fadeSamples
			want := []float64{.25 * linear(-12*f), .25 * linear(-12-6*f), .5 * linear(-12) * (f + (1-f)*.5*linear(-6))}[k]
			// Allow rounding in the float32 coefficients, multiplications and sum.
			if math.Abs(float64(v)-want) > 1e-6 {
				t.Errorf("edit %d frame %d: got %g want %g", k, i, v, want)
				break
			}
		}
	}
}

func TestStageRampStereo(t *testing.T) {
	for _, merged := range []bool{false, true} {
		s := stage{input: 1, correction: 1, merged: merged, ir: newFIR([]float32{.5}), second: &irChannel{ir: newFIR([]float32{.5})}}
		c := chain{stages: []stage{s}, right: &rightChannel{}, splitAt: 0}
		var p plan
		var l, r [64]float32
		run := func(gain, mix float32) {
			p.params[0].in, p.params[0].out, p.Blocks[0].Mix = gain, gain, mix
			for i := range l {
				l[i] = .5
			}
			if !c.process(l[:], r[:], &p) || l != r {
				t.Fatal("channel mismatch", merged)
			}
		}
		run(1, 0)
		run(.5, 1)
		if l[0] >= .5 || l[0] < .49 {
			t.Fatal("missing dry path", l[0])
		}
		// Reverse mid-fade. Both channels must start from the current value.
		last := l[63]
		run(1, 0)
		if l[0] <= last || l[0]-last > .005 {
			t.Fatal("jump", last, l[0])
		}
		if n := testing.AllocsPerRun(100, func() { run(.5, 1); run(1, 0) }); n != 0 {
			t.Fatal("allocations", n)
		}
		c.muted = true
		run(.5, 1)
		if l[0] != .0625 {
			t.Fatal("mute did not settle", l[0])
		}
	}
}
