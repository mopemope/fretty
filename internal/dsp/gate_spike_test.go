package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestGateIsolatedSpike(t *testing.T) {
	gate := DefaultGate()
	gate.Enabled = true
	p, err := (Edit{Gate: gate}).compile(0)
	if err != nil {
		t.Fatal(err)
	}
	// A one-sample glitch at a callback boundary, with a quiet noise
	// floor before and after. No sample should escape the closed gain.
	input := make([]float32, 4800)
	for i := range input {
		input[i] = .0003 * float32(math.Cos(2*math.Pi*60*float64(i)/48000))
	}
	for _, i := range []int{0, 127, 256, 511} {
		input[i] = -.25
	}
	render := func(step int) []float32 {
		var g gateState
		x := slices.Clone(input)
		for i := 0; i < len(x); i += step {
			g.process(x[i:min(i+step, len(x))], p.gate)
		}
		return x
	}
	x := render(len(input))
	for _, step := range []int{1, 17, 64, 128, 256, 512} {
		if !slices.Equal(x, render(step)) {
			t.Fatal("split", step)
		}
	}
	var peak, noise float64
	for i, v := range x {
		peak = max(peak, math.Abs(float64(v)))
		if i >= 512 {
			noise = max(noise, math.Abs(float64(v)))
		}
	}
	t.Logf("peak %.9g, noise after spike %.9g", peak, noise)
	// Float32 rounding of the input and attenuation coefficient.
	if peak > .25*1e-4*1.000001 || noise > .0003*1e-4*1.000001 {
		t.Fatal("isolated spike opened gate")
	}
}

func TestGateQuietNotes(t *testing.T) {
	gate := DefaultGate()
	gate.Enabled = true
	p, err := (Edit{Gate: gate}).compile(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, hz := range []float64{41.2, 82.4, 110, 329.63, 1320, 4400, 12000} {
		var g gateState
		first := -1
		for i := range 4800 {
			v := float32(p.gate.open * 1.01 * math.Sin(2*math.Pi*hz*float64(i)/48000))
			if first < 0 && math.Abs(float64(v)) >= p.gate.open {
				first = i
			}
			x := [1]float32{v}
			g.process(x[:], p.gate)
			if first >= 0 && i >= first+10 && x[0] != v {
				t.Fatalf("%g Hz lost note at %d", hz, i)
			}
		}
		if first < 0 {
			t.Fatalf("%g Hz never reached threshold", hz)
		}
	}
}

// A weak pick may only exceed the opening threshold once. Confirm
// either order across a zero crossing, including across callbacks.
func TestGatePickConfirmation(t *testing.T) {
	gate := DefaultGate()
	gate.Enabled = true
	gate.Hold = 0
	p, err := (Edit{Gate: gate}).compile(0)
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]float32{{.002, -.0012}, {.0012, -.002}} {
		var g gateState
		run := func(v float32) {
			x := [1]float32{v}
			g.process(x[:], p.gate)
		}
		run(pair[0])
		run(0)
		if g.open {
			t.Fatal("unconfirmed peak")
		}
		run(pair[1])
		if !g.open {
			t.Fatal("missed weak pick", pair)
		}
		run(0)
		run(.0012)
		if g.open {
			t.Fatal("old peak reopened gate", pair)
		}
	}
}

// A low note only 1 dB above threshold must survive the gaps between
// its peaks with the suggested Hold. Keep a zero Hold available for cuts.
func TestGateBassHold(t *testing.T) {
	for _, hz := range []int{62, 82, 110} {
		x := make([]float32, 9600)
		for i := range x {
			x[i] = float32(linear(-54) * math.Sin(2*math.Pi*float64(i*hz)/48000))
		}
		for _, hold := range []int{0, 5} {
			p, err := (Edit{Gate: Gate{Enabled: true, Threshold: -55, Range: 80, Release: 10, Hold: hold}}).compile(0)
			if err != nil {
				t.Fatal(err)
			}
			var g gateState
			y := slices.Clone(x)
			for part := range slices.Chunk(y, 83) {
				g.process(part, p.gate)
			}
			if slices.Equal(x[1000:], y[1000:]) != (hold == 5) {
				t.Fatal(hz, hold)
			}
		}
	}
}
