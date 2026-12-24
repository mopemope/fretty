package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestGateRangeEdit(t *testing.T) {
	render := func(step int) []float32 {
		var g gateState
		x := make([]float32, 1+2*fadeSamples)
		for i := range x {
			x[i] = .05
		}
		pos := 0
		run := func(depth, n int) {
			p, err := (Edit{Gate: Gate{Enabled: true, Threshold: -20, Release: 2000, Range: depth}}).compile(0)
			if err != nil {
				t.Fatal(err)
			}
			for end := pos + n; pos < end; {
				j := min(pos+step, end)
				g.process(x[pos:j], p.gate)
				pos = j
			}
		}
		run(40, 1)
		run(0, fadeSamples)
		run(40, fadeSamples)
		return x
	}
	x := render(512)
	for _, step := range []int{1, 17, 128} {
		if !slices.Equal(x, render(step)) {
			t.Fatal("split", step)
		}
	}
	var peak float64
	for i, v := range x[1:] {
		peak = max(peak, math.Abs(float64(v-x[i])))
	}
	t.Logf("peak step %.9f, final level %.9f", peak, x[len(x)-1])
	// A linear transition plus float32 rounding of both products.
	if peak > .0495/fadeSamples+1e-8 || x[fadeSamples] != .05 || x[len(x)-1] != x[0] {
		t.Fatal("range transition")
	}
}

func TestGateHoldEdit(t *testing.T) {
	gate := DefaultGate()
	gate.Enabled = true
	gate.Hold = 1000
	var g gateState
	run := func(v float32, n int) {
		p, err := (Edit{Gate: gate}).compile(0)
		if err != nil {
			t.Fatal(err)
		}
		for range n {
			g.process([]float32{v}, p.gate)
		}
	}
	run(.2, 12)
	run(0, 96)
	gate.Hold = 1
	run(0, 1)
	if g.open {
		t.Error("shorter hold did not apply")
	}
	run(.2, 12)
	run(0, 24)
	gate.Hold = 2
	run(0, 72)
	if !g.open {
		t.Error("longer hold did not apply")
	}
	run(0, 1)
	if g.open {
		t.Error("edit restarted hold")
	}
}

func TestGateRangeReversal(t *testing.T) {
	gate := DefaultGate()
	gate.Enabled = true
	gate.Range = 0
	a, err := (Edit{Gate: gate}).compile(0)
	if err != nil {
		t.Fatal(err)
	}
	gate.Range = 80
	b, err := (Edit{Gate: gate}).compile(0)
	if err != nil {
		t.Fatal(err)
	}
	var g gateState
	var block [64]float32
	run := func(level float32, p *plan) {
		for i := range block {
			block[i] = level
		}
		g.process(block[:], p.gate)
	}
	run(.2, a)
	if !g.open || block[0] != .2 {
		t.Fatal("zero range must track input at unity")
	}
	run(.2, b)
	if block[0] != .2 || block[63] != .2 {
		t.Fatal("range cut an open note")
	}
	g = gateState{}
	run(.0001, a)
	run(.0001, b)
	last := block[63]
	run(.0001, a)
	if block[0] <= last || block[0]-last > .0001/fadeSamples+1e-10 {
		t.Fatal("jump on reversal")
	}
	if n := testing.AllocsPerRun(100, func() { run(.0001, b); run(.0001, a) }); n != 0 {
		t.Fatal("allocations", n)
	}
}
