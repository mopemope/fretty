package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestDriveReverseDuringFade(t *testing.T) {
	m := fxProcessor(t, FX{})
	x := make([]float32, 129)
	for i := range x {
		x[i] = .01
	}
	if !m.Process(x[:1], x[:1]) {
		t.Fatal("initial")
	}
	e := m.Settings()
	e.FX.Drive = Drive{Enabled: true, GainDB: 30, ToneHz: 12000, Mix: 100}
	for i := range 2 {
		e.FX.Drive.Enabled = i == 0
		if err := m.UpdateLiveEffects(e); err != nil {
			t.Fatal(err)
		}
		block := x[1+i*64 : 1+(i+1)*64]
		if !m.Process(block, block) {
			t.Fatal(i)
		}
	}
	if slices.Max(x[65:]) > x[64] || x[128] != .01 {
		t.Fatal(x[64], x[128])
	}
}

func TestDriveCompensatedSwitch(t *testing.T) {
	d := Drive{Enabled: true, ToneHz: 500, Mix: 100}
	m := fxProcessor(t, FX{Drive: d})
	for _, gain := range []int{0, 30, 0} {
		e := m.Settings()
		e.FX.Drive.GainDB, e.FX.Drive.LevelDB = gain, -gain
		if err := m.UpdateLiveEffects(e); err != nil {
			t.Fatal(err)
		}
		x := make([]float32, 512)
		for i := range x {
			x[i] = .01
		}
		if !m.Process(x, x) || slices.Max(x) > .010001 || x[511] < .0095 {
			t.Fatal(gain, slices.Max(x), x[511])
		}
	}
}

func TestDriveInsert(t *testing.T) {
	d := Drive{Enabled: true, ToneHz: 12000, Mix: 100}
	m := fxProcessor(t, FX{Drive: d})
	x := []float32{1, -1, 0}
	pole := math.Exp(-math.Pi / 2)
	want := float32((1 - pole) / math.Sqrt2)
	second := -math.Pow(1-pole, 2) / math.Sqrt2
	if !m.Process(x, x) || !slices.Equal(x, []float32{want, float32(second), float32(second * pole)}) {
		t.Fatal(x)
	}
	if got := m.TakeFXPeaks().Drive; got.Input != 1 || got.Output != want {
		t.Fatal(got)
	}
	d.ToneHz, d.GainDB, d.LevelDB, d.Mix = 1500, 24, -12, 65
	render := func(step int) []float32 {
		m := fxProcessor(t, FX{Drive: d})
		x := make([]float32, 4096)
		for i := range x {
			x[i] = .125
		}
		for i := 0; i < len(x); {
			if i == 997 || i == 2007 {
				e := m.Settings()
				e.FX.Drive.Enabled = i == 2007
				e.FX.Drive.ToneHz = 8000
				if err := m.UpdateLiveEffects(e); err != nil {
					t.Fatal(err)
				}
			}
			end := min(i+step, len(x))
			for _, at := range []int{997, 2007} {
				if at > i {
					end = min(end, at)
				}
			}
			if !m.Process(x[i:end], x[i:end]) {
				t.Fatal(i)
			}
			i = end
		}
		if x[997+fadeSamples] != .125 || x[0] >= x[500] || x[997] == .125 {
			t.Fatal("fade or tone")
		}
		var block [128]float32
		if n := testing.AllocsPerRun(100, func() { m.Process(block[:], nil) }); n != 0 {
			t.Fatal(n)
		}
		return x
	}
	if !slices.Equal(render(17), render(512)) {
		t.Fatal("partition")
	}
	for _, bad := range []Drive{{GainDB: 31, ToneHz: 500}, {LevelDB: 1, ToneHz: 500}, {ToneHz: 499}, {ToneHz: 16001}, {Mix: 101, ToneHz: 500}} {
		if (FX{Drive: bad}).Validate() == nil {
			t.Fatal(bad)
		}
	}
}
