package dsp

import (
	"math"
	"testing"
)

func TestRigTrimPlayback(t *testing.T) {
	m, err := identityRig(t, "").Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetRigTrimDB(-12)
	m.SetMuted(false)
	render := func(n int) []float32 {
		l, r := make([]float32, n), make([]float32, n)
		for i := range l {
			l[i] = .25
		}
		if ok, muted := m.ProcessStereoGeneration(l, r, l, m.Generation()); !ok || muted {
			t.Fatal("render failed")
		}
		for i := range l {
			if l[i] != r[i] {
				t.Fatal("stereo", i)
			}
		}
		return l
	}
	// Allow one float32 rounding step on the ramp target and product.
	check := func(x float32, db float64) {
		if math.Abs(float64(x)-.25*linear(db)) > 3e-8 {
			t.Fatalf("sample %g, expected %g dB", x, db)
		}
	}
	check(render(1)[0], -12)
	if err := m.UpdateMatchedEffects(m.Settings(), -6); err != nil {
		t.Fatal(err)
	}
	x := append(render(37), render(203)...)
	for i, v := range x {
		check(v, -12+6*float64(i+1)/240)
	}
	if err := m.UpdateEffects(m.Settings()); err != nil {
		t.Fatal(err)
	}
	check(render(1)[0], -6)
	m.SetBypass(true)
	check(render(240)[239], 0)
	m.SetBypass(false)
	m.SetMuted(true)
	if err := m.UpdateMatchedEffects(m.Settings(), -18); err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	check(render(1)[0], -18)
	m.ToggleTuner()
	check(render(240)[239], 0)
	m.ToggleTuner()
	check(render(240)[239], -18)
	var buf [128]float32
	if allocs := testing.AllocsPerRun(100, func() { m.Process(buf[:], buf[:]) }); allocs != 0 {
		t.Fatal(allocs)
	}
}

func TestRigBoost(t *testing.T) {
	m, err := identityRig(t, "").Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetRigTrimDB(12)
	m.SetMuted(false)
	buf := []float32{.1}
	if !m.Process(buf, buf) || math.Abs(float64(buf[0])-.1*linear(6)) > 3e-8 {
		t.Fatal("wanted bounded 6 dB boost", buf)
	}
}
