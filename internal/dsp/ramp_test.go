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
