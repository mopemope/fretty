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

		// The Amp knob leaves the auto/manual boundary and calibration intact.
		e.Blocks[0].AmpGain.DB = 4
		if err := m.UpdateEffects(e); err != nil || m.Correction(0).Input != -4 {
			t.Fatal("auto + gain", err)
		}
		x := []float32{.5}
		if !m.Process(x, x) || x[0] != .5 {
			t.Fatal("expected unity", x)
		}
		e.Blocks[0].AmpGain.DB = 0
		if err := m.UpdateEffects(e); err != nil {
			t.Fatal(err)
		}
		if !m.Process(make([]float32, fadeSamples), nil) {
			t.Fatal("gain ramp")
		}
		x = []float32{.5}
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

func TestInputTrimLabel(t *testing.T) {
	r := identityRig(t, "")
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	check := func(want string) {
		t.Helper()
		if got := m.InputTrimLabel(); got != want {
			t.Fatalf("got %q want %q", got, want)
		}
	}
	m.ApplyAutoNAM(new(11.))
	check("No NAM ref")
	if err := os.WriteFile(r.Blocks[0].File, []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1],"metadata":{"input_level_dbu":0}}`), 0600); err != nil {
		t.Fatal(err)
	}
	m, err = r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	check("No device ref")
	m.ApplyAutoNAM(new(0.))
	check("Auto +0.00 dB")
	m.ApplyAutoNAM(new(13.))
	check("Over +12 dB limit")
	m.ApplyAutoNAM(new(-3.))
	e := m.Settings()
	e.Master.Bass++
	if err := m.UpdateEffects(e); err != nil {
		t.Fatal(err)
	}
	check("Auto -3.00 dB")
	e.Blocks[0].InDB = 1
	if err := m.UpdateEffects(e); err != nil {
		t.Fatal(err)
	}
	check("Manual +1 dB")
	e.Blocks[0].Bypass = true
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	check("Bypassed")
	r.Blocks[0].Calibrate, r.FullScale = true, new(2.)
	m, err = r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.ApplyAutoNAM(new(9.))
	check("Calibrated +2.00 dB")
}
