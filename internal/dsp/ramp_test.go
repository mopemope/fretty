package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestGainRamp(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	m.SetGainTarget(-60, 0)
	var x [240]float32
	for i := range x {
		x[i] = 1
	}
	m.Process(x[:17], x[:17])
	m.SetGainTarget(-60, 0)
	m.Process(x[17:120], x[17:120])
	for i, v := range x[:120] {
		if math.Abs(float64(v)-math.Pow(10, -3*float64(i+1)/240)) > 1e-6 {
			t.Fatal(i, v)
		}
	}
	m.SetGainTarget(0, 0)
	m.Process(x[120:], x[120:])
	if math.Abs(float64(x[239])-math.Pow(10, -.75)) > 1e-6 {
		t.Fatal(x[239])
	}
	m.SetGains(-60, 0)
	m.Process(x[:1], []float32{1})
	if x[0] != .001 {
		t.Fatal(x[0])
	}
	m.SetGainTarget(0, -60)
	for i := range x {
		x[i] = 1
	}
	m.Process(x[:], x[:])
	for i, v := range x {
		if math.Abs(float64(v)-.001) > 1e-9 {
			t.Fatal(i, v)
		}
	}
	if m.outputGain.remaining != 0 || x[239] != .001 {
		t.Fatal(m.outputGain)
	}
	m.SetGainTarget(0, 0)
	m.Process(x[:1], x[:1])
	m.SetMuted(true)
	m.Process(x[:], x[:])
	if m.outputGain.remaining != 0 || slices.Max(x[:]) != 0 {
		t.Fatal(m.outputGain)
	}
	m.SetMuted(false)
	in := tone(240)
	m.Process(x[:], in)
	if !slices.Equal(x[:], in) {
		t.Fatal("unity changed")
	}
}
func rampLoop() func() {
	var m Mono
	m.SetMuted(false)
	in := tone(256)
	var out [256]float32
	db := -60
	return func() { m.SetGainTarget(db, -60-db); db = -60 - db; m.Process(out[:], in) }
}
func TestRampAllocation(t *testing.T) {
	if n := testing.AllocsPerRun(100, rampLoop()); n != 0 {
		t.Fatal(n)
	}
}
func BenchmarkRamp(b *testing.B) {
	run := rampLoop()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}

// Halfway from (-60,0) to (0,0), the current pair is (-30,0).
// Retarget only OUT. Both endpoints sum to -30 dB, so the dry level
// must stay constant even though IN was already moving toward 0.
func TestRetargetOneGainDuringRamp(t *testing.T) {
	var m Mono
	var in, out [240]float32
	for i := range in {
		in[i] = 1
	}
	m.SetGains(-60, 0)
	m.SetMuted(false)
	m.Process(out[:1], in[:1])
	m.SetGainTarget(0, 0)
	m.Process(out[:120], in[:120])
	start := out[119]
	m.SetGainTarget(0, -30)
	for _, block := range [][]float32{out[:17], out[17:120], out[120:]} {
		m.SetGainTarget(0, -30)
		m.Process(block, in[:len(block)])
	}
	for i, x := range out {
		if math.Abs(float64(x-start)) > 1e-7 {
			t.Fatalf("sample %d: %g, expected %g", i, x, start)
		}
	}
	if out[239] != float32(math.Pow(10, -1.5)) || m.inputGain.remaining != 0 || m.outputGain.remaining != 0 {
		t.Fatal(m.inputGain, m.outputGain)
	}
}

func TestConcurrentGainPairs(t *testing.T) {
	var m Mono
	m.SetGains(-60, 0)
	m.SetMuted(false)
	var in, out [17]float32
	for i := range in {
		in[i] = 1
	}
	m.Process(out[:], in[:])
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 10000 {
			m.SetGainTarget(0, -60)
			m.SetGainTarget(-60, 0)
		}
	}()
	for range 1000 {
		m.Process(out[:], in[:])
		for _, x := range out {
			if math.Abs(float64(x)-.001) > 1e-9 {
				t.Errorf("torn pair: %g", x)
				<-done
				return
			}
		}
	}
	<-done
}
