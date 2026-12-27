package dsp

import (
	"math"
	"testing"
)

func TestGateLearn(t *testing.T) {
	rig := identityRig(t, "")
	rig.Gate = DefaultGate()
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	measure := func(amp float32, impulse bool) {
		t.Helper()
		var x [320]float32
		for range 300 {
			if impulse {
				x[0] = amp
			} else {
				for i := range x {
					x[i] = amp
				}
			}
			if ok, muted := m.ProcessBlock(x[:], x[:]); !ok || !muted || x != [320]float32{} {
				t.Fatal("audible or fault")
			}
		}
	}
	for _, in := range []int{0, 6, -12} {
		m.SetGains(in, 0)
		g := m.LearnGate()
		g.Start()
		measure(.0009, false)
		if step, _ := g.Progress(); step != GateWaitNote {
			t.Fatal(step)
		}
		g.Start()
		measure(.009, false)
		lo, hi, why := g.Proposal(&m.Controls)
		if why != "" || lo != -54+in || hi != -44+in {
			t.Fatal(lo, hi, why)
		}
		m.SetGainTarget(in+1, 0)
		m.SetGainTarget(in, 0)
		if g.Valid(&m.Controls) {
			t.Fatal("stale suggestion")
		}
	}
	m.SetGains(6, 0)
	for _, tc := range []struct {
		noise, note float32
		impulse     bool
	}{
		{0, .02, false}, {.01, .02, false}, {.001, .02, true}, {.001, .6, false}, {1, .1, false}, {.001, float32(math.NaN()), false},
	} {
		g := m.LearnGate()
		g.Start()
		measure(tc.noise, false)
		g.Start()
		measure(tc.note, tc.impulse)
		if _, _, why := g.Proposal(&m.Controls); why == "" {
			t.Fatal(tc)
		}
	}
	g := m.LearnGate()
	g.Start()
	var x [64]float32
	if n := testing.AllocsPerRun(100, func() { m.Process(x[:], x[:]) }); n != 0 {
		t.Fatal(n)
	}
	m.SetMuted(false)
	m.SetMuted(true)
	if g.Valid(&m.Controls) {
		t.Fatal("interruption")
	}
}

func TestGateLearnConcurrent(t *testing.T) {
	rig := identityRig(t, "")
	rig.Gate = DefaultGate()
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	g := m.LearnGate()
	g.Start()
	done := make(chan struct{})
	go func() {
		defer close(done)
		var x [128]float32
		for range 750 {
			for i := range x {
				x[i] = .001
			}
			m.Process(x[:], x[:])
		}
	}()
	for {
		select {
		case <-done:
			if step, _ := g.Progress(); step != GateWaitNote {
				t.Fatal(step)
			}
			if err := m.UpdateEffects(m.Settings()); err != nil {
				t.Fatal(err)
			}
			if g.Valid(&m.Controls) {
				t.Fatal("stale plan")
			}
			return
		default:
			g.Progress()
			if _, _, why := g.Proposal(&m.Controls); why == "" {
				t.Fatal("early suggestion")
			}
		}
	}
}
