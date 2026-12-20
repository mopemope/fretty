package dsp

import (
	"bytes"
	"math"
	"os"
	"testing"
)

func TestAutoNAM(t *testing.T) {
	r := identityRig(t, "", "")
	file := r.Blocks[0].File
	load := func() *Mono {
		m, err := r.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	if load().ApplyAutoNAM(new(11.)) != 0 {
		t.Fatal("missing metadata")
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(file, bytes.Replace(data, []byte("{"), []byte(`{"metadata":{"input_level_dbu":15},`), 1), 0600); err != nil {
		t.Fatal(err)
	}
	single, err := LoadSessionNAM(file, "", true)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []*Mono{load(), single} {
		if m.ApplyAutoNAM(nil) != 0 || m.ApplyAutoNAM(new(28.)) != 0 || m.ApplyAutoNAM(new(11.)) != -4 || m.Correction(0).Input != -4 {
			t.Fatal("reference")
		}
		e := m.Settings()
		e.Blocks[0].InDB = -2
		if m.UpdateEffects(e) != nil || m.Correction(0).Input != 0 {
			t.Fatal("manual trim")
		}
		e.Blocks[0].InDB = 0
		if m.UpdateEffects(e) != nil || m.Correction(0).Input != -4 {
			t.Fatal("restore")
		}
		m.SetMuted(false)
		e.Blocks[0].InDB = 1
		if m.UpdateEffects(e) == nil || m.Correction(0).Input != -4 {
			t.Fatal("live override")
		}
		e.Blocks[0].InDB = 0
		if err := m.UpdateEffects(e); err != nil {
			t.Fatal(err)
		}

		x := []float32{.5}
		if !m.Process(x, x) || math.Abs(float64(x[0])-.5*math.Pow(10, -4./20)) > 1e-7 {
			t.Fatal(x)
		}
	}
	r.Blocks[0].InDB = -4
	if load().ApplyAutoNAM(new(11.)) != 0 {
		t.Fatal("stacked manual trim")
	}
	r.Blocks[0].InDB = 0
	r.FullScale = new(16.)
	r.Blocks[0].Calibrate = true
	m := load()
	if m.ApplyAutoNAM(new(11.)) != 0 || m.Correction(0).Input != 1 {
		t.Fatal("explicit calibration")
	}
}
