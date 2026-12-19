package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestGateSwitch(t *testing.T) {
	// Keep the signal below the -20 dB opening threshold throughout.
	// A closed gate with a 40 dB range passes 1% of the input.
	render := func(step int) []float32 {
		var c chain
		e := Edit{Gate: Gate{Threshold: -20, Hold: 1, Release: 10, Range: 40}}
		x := make([]float32, 1+2*fadeSamples)
		for i := range x {
			x[i] = .05
		}
		pos := 0
		run := func(on bool, n int) {
			e.Gate.Enabled = on
			p, err := e.compile(0)
			if err != nil {
				t.Fatal(err)
			}
			end := pos + n
			for pos < end {
				next := min(end, pos+step)
				if !c.process(x[pos:next], nil, p) {
					t.Fatal("process")
				}
				pos = next
			}
		}
		run(false, 1)
		run(true, fadeSamples)
		run(false, fadeSamples)
		return x
	}
	x := render(512)
	for _, step := range []int{1, 17, 128} {
		if !slices.Equal(x, render(step)) {
			t.Fatal("split", step)
		}
	}
	if math.Abs(float64(x[fadeSamples])-.0005) > 1e-9 || x[len(x)-1] != .05 {
		t.Fatal("endpoints")
	}
	var peak float64
	for i, v := range x[1:] {
		peak = max(peak, math.Abs(float64(v-x[i])))
	}
	t.Log("peak step", peak)
	// One linear step plus allowance for float32 rounding.
	if peak > .0495/fadeSamples+1e-8 {
		t.Fatal("gate switch discontinuity")
	}
}

func TestGateSwitchReversal(t *testing.T) {
	var g gateSwitch
	var x, dry [64]float32
	p := gateParams{open: .1, close: .05, floor: .01, release: .01}
	run := func(enabled bool) {
		for i := range x {
			x[i] = .025
		}
		g.apply(x[:], dry[:], p, enabled)
	}
	run(true)
	if x[0] != .025*float32(.01) {
		t.Fatal("initial gate leaked", x[0])
	}
	run(false)
	previous := x
	run(true)
	if x[0] != previous[62] || x[63] != .025*float32(.01) {
		t.Fatal("fade restarted")
	}
	if n := testing.AllocsPerRun(100, func() { run(false); run(true) }); n != 0 {
		t.Fatal("allocations", n)
	}
}
