package dsp

import (
	"math"
	"math/cmplx"
)

// CabCheck describes one channel of a cabinet IR. LossDB measures only
// destructive interference between dry and wet at the current Mix.
type CabCheck struct {
	Onset, Polarity int
	Hz              int
	LossDB          float64
}

// CheckCab runs offline on a pinned block. Room and reverb reflections
// have different timing semantics and must not be treated as cabinets.
func (b Block) CheckCab() ([]CabCheck, error) {
	if !b.IsCabIR() {
		return nil, nil
	}
	data, _, err := b.ReadAsset()
	if err != nil {
		return nil, err
	}
	channels, err := decodeIR(data)
	if err != nil {
		return nil, err
	}
	if b.EQ == (EQ{}) {
		b.EQ = DefaultEQ()
	}
	e := Edit{Gate: DefaultGate()}
	e.Blocks[0] = BlockEdit{InDB: b.InDB, Mix: b.Mix, EQ: b.EQ}
	p, err := e.compile(1)
	if err != nil {
		return nil, err
	}
	a := p.params[0]
	eq := a.post
	if b.EQ.Position == "pre" {
		eq = a.pre
	}
	result := make([]CabCheck, len(channels))
	for i, taps := range channels {
		result[i] = inspectCab(taps, eq, float64(a.in), float64(b.Mix), b.Bypass)
	}
	return result, nil
}

func cabOnset(taps []float32) CabCheck {
	var c CabCheck
	var peak float64
	for _, v := range taps {
		peak = max(peak, math.Abs(float64(v)))
	}
	if peak == 0 {
		return c
	}
	// Ignore leading noise below -40 dB relative to the strongest tap.
	for i, v := range taps {
		if math.Abs(float64(v)) >= peak*.01 {
			c.Onset, c.Polarity = i, int(math.Copysign(1, float64(v)))
			break
		}
	}
	return c
}

// Use the later channel so a stereo Cab enters the fade as a pair.
func cabWait(channels [][]float32) int {
	var wait int
	for _, ch := range channels {
		wait = max(wait, cabOnset(ch).Onset)
	}
	return wait
}

func inspectCab(taps []float32, eq filters, gain, mix float64, bypass bool) CabCheck {
	c := cabOnset(taps)
	if c.Polarity == 0 || bypass || mix == 0 || mix == 1 {
		return c
	}
	dry := 1 - mix
	for hz := 20; hz <= 12000; hz += 10 {
		z := cmplx.Rect(1, -2*math.Pi*float64(hz)/48000)
		var h complex128
		for j := len(taps) - 1; j >= 0; j-- {
			h = h*z + complex(float64(taps[j]), 0)
		}
		for _, q := range eq.sections[:eq.count] {
			h *= (complex(q.b0, 0) + z*(complex(q.b1, 0)+z*complex(q.b2, 0))) / (1 + z*(complex(q.a1, 0)+z*complex(q.a2, 0)))
		}
		wet := h * complex(mix*gain, 0)
		// Compare with the same magnitudes in phase. A native IR notch
		// alone is not a cancellation introduced by the Mix control.
		ratio := cmplx.Abs(complex(dry, 0)+wet) / (dry + cmplx.Abs(wet))
		loss := 20 * math.Log10(max(1e-6, ratio))
		// Resolve numerical ties (below a microdecibel) in favor of
		// the lowest frequency, independent of floating-point roundoff.
		if loss < c.LossDB-1e-6 {
			c.Hz, c.LossDB = hz, loss
		}
	}
	return c
}
