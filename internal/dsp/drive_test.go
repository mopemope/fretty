package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestDriveSceneGainSwitch(t *testing.T) {
	rig := identityRig(t, "")
	rig.Blocks[0].OutDB = 12
	for _, resume := range []bool{false, true} {
		m, err := rig.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		m.SetGains(0, 12)
		m.SetMuted(false)
		var x, y [fadeSamples]float32
		for i := range x {
			x[i] = .04
		}
		if !m.Process(y[:], x[:]) {
			t.Fatal("prime")
		}
		before := m.Settings()
		next := before
		next.FX.Drive = Drive{Enabled: true, GainDB: 30, ToneHz: 16000, Mix: 100}
		if resume {
			m.SetMuted(true)
			m.SetMuted(false)
		}
		err = m.UpdateEffectsAndGains(next, 0, -14)
		if !m.Process(y[:], x[:]) || slices.Max(y[:]) > .64 || y[0] < .63 || m.Settings() != before || err != ErrDriveGainLive {
			t.Errorf("resume=%t live switch peak %g, err %v", resume, slices.Max(y[:]), err)
		}
		m.SetMuted(true)
		if err := m.UpdateEffectsAndGains(next, 0, -14); err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		if !m.Process(y[:], x[:]) || slices.Max(y[:]) > .64 || y[fadeSamples-1] < .62 {
			t.Fatal("muted recall", slices.Max(y[:]))
		}
	}
}

func TestDriveQueuedScenes(t *testing.T) {
	for _, frames := range []int{0, 17, fadeSamples - 1, fadeSamples} {
		m := fxProcessor(t, FX{})
		var x [fadeSamples]float32
		m.Process(x[:], nil)
		e := m.Settings()
		if err := m.UpdateEffectsAndGains(e, 0, -14); err != nil {
			t.Fatal(err)
		}
		if frames > 0 {
			m.Process(x[:frames], nil)
		}
		e.FX.Drive = Drive{Enabled: true, GainDB: 30, ToneHz: 16000, Mix: 100}
		err := m.UpdateEffectsAndGains(e, 0, -14)
		if frames < fadeSamples {
			if err != ErrDriveGainLive {
				t.Errorf("Drive after %d gain frames: %v", frames, err)
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		m.Process(x[:17], nil)
		if err := m.UpdateEffectsAndGains(e, 0, 0); err != ErrDriveGainLive {
			t.Fatal("gain during Drive fade", err)
		}
		m.Process(x[17:], nil)
		if err := m.UpdateEffectsAndGains(e, 0, 0); err != nil {
			t.Fatal(err)
		}
	}
}

func TestDriveBypassedScene(t *testing.T) {
	m := fxProcessor(t, FX{})
	m.SetBypass(true)
	var x [fadeSamples]float32
	m.Process(x[:], nil)
	e := m.Settings()
	if err := m.UpdateEffectsAndGains(e, 0, -14); err != nil {
		t.Fatal(err)
	}
	m.Process(x[:], nil)
	e.FX.Drive = Drive{Enabled: true, GainDB: 12, ToneHz: 16000, Mix: 100}
	if err := m.UpdateEffectsAndGains(e, 0, -14); err != nil {
		t.Fatal("gain did not settle in bypass", err)
	}
	m.Process(x[:], nil)
	if err := m.UpdateEffectsAndGains(e, 0, -12); err != nil {
		t.Fatal("Drive did not settle in bypass", err)
	}
}

func TestDriveCombinedEdits(t *testing.T) {
	m := fxProcessor(t, FX{})
	e := m.Settings()
	e.FX = e.FX.WithDefaults()
	e.FX.Drive.Enabled = true
	stage := e
	stage.Blocks[0].OutDB = -6
	comp := e
	comp.FX.Compressor.Enabled = true
	comp.FX.Compressor.Makeup = -6
	for _, edit := range []Edit{stage, comp} {
		if err := m.UpdateLiveEffects(edit); err != ErrDriveGainLive {
			t.Fatal(err)
		}
	}
	if err := m.UpdateEffectsAndGains(e, 0, 0); err != nil {
		t.Fatal("Drive alone", err)
	}
	e.FX.Drive.Mix = 0
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	var block [fadeSamples]float32
	m.Process(block[:], nil)
	e.FX.Drive.Enabled = false
	if err := m.UpdateEffectsAndGains(e, 0, -3); err != nil {
		t.Fatal("inactive Drive", err)
	}
}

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

// The guard should hold until the last sample of a trim-only ramp.
func TestDriveWaitsForRigTrim(t *testing.T) {
	r := identityRig(t, "")
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetRigTrimDB(-12)
	m.SetMuted(false)
	var x [64]float32
	if !m.Process(x[:], nil) {
		t.Fatal("prime failed")
	}
	if err := m.UpdateMatchedEffects(m.Settings(), -11); err != nil {
		t.Fatal(err)
	}
	e := m.Settings()
	e.FX.Drive = e.FX.WithDefaults().Drive
	e.FX.Drive.Enabled = true
	for left := fadeSamples; left > 1; {
		n := min(len(x), left-1)
		if !m.Process(x[:n], nil) {
			t.Fatal("ramp failed")
		}
		left -= n
		if err := m.UpdateLiveEffects(e); err != ErrDriveGainLive {
			t.Fatalf("Drive with %d samples left: %v", left, err)
		}
	}
	if !m.Process(x[:1], nil) {
		t.Fatal("final sample")
	}
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal("rejected Drive after ramp", err)
	}
}
