package dsp

import "math"

const namDelay = 48

// The two models each advance exactly once per 48 kHz frame.
// Only the resampling FIRs and interleaved scratch run at 96 kHz.
type doubleNAM struct {
	even, odd  namProcessor
	up, down   *fir
	dry, right laneState
	hi         [1024]float32
	phase      [512]float32
}

func halfBand() []float32 {
	// 97-tap Blackman-windowed half-band filter. Two 48-sample delays
	// at 96 kHz give a combined latency of 48 base-rate samples.
	h := make([]float32, 97)
	for i := range h {
		n := i - 48
		if n == 0 {
			h[i] = .5
		} else if n%2 != 0 {
			a := math.Pi * float64(n)
			h[i] = float32(math.Sin(a/2) / a * (.42 + .5*math.Cos(a/48) + .08*math.Cos(a/24)))
		}
	}
	return h
}

func newDoubleNAM(even, odd namProcessor, merged bool) *doubleNAM {
	h := halfBand()
	d := &doubleNAM{even: even, odd: odd, up: newFIR(h), down: newFIR(h)}
	d.dry.delay = make([]float32, namDelay)
	if merged {
		d.right.delay = make([]float32, namDelay)
	}
	return d
}

// Process receives at most 512 frames from chain.process.
func (p *doubleNAM) Process(in, x []float32) {
	copy(x, in)
	h, y := p.hi[:2*len(x)], p.phase[:len(x)]
	for i, v := range x {
		h[2*i], h[2*i+1] = 2*v, 0
	}
	p.up.process(h)
	for i := range x {
		x[i], y[i] = h[2*i], h[2*i+1]
	}
	p.even.Process(x, x)
	p.odd.Process(y, y)
	for i, v := range x {
		if !finite(v) || !finite(y[i]) {
			x[0] = float32(math.NaN())
			return
		}
		h[2*i], h[2*i+1] = v, y[i]
	}
	p.down.process(h)
	for i := range x {
		x[i] = h[2*i]
	}
}

// Keep the dry histories running even at full wet and during block bypass.
// Average the original stereo input before replacing R with its delayed dry.
func (p *doubleNAM) alignDry(x, right, dry []float32, bypass bool) {
	for i, l := range x {
		dry[i] = p.dry.push(l)
		if p.right.delay != nil {
			r := right[i]
			right[i] = p.right.push(r)
			x[i] = float32((float64(l) + float64(r)) * .5)
		}
		if bypass {
			x[i] = dry[i]
		}
	}
}

// OversampleDelay reports only the fixed resampling latency in 48 kHz frames.
func (c *Controls) OversampleDelay() int { return c.oversampleDelay }

func (p *doubleNAM) resetFilters() {
	p.up.reset()
	p.down.reset()
}

func (c *chain) resetOversampling() {
	c.bypassDelay.filled = 0
	for i := range c.stages {
		if d, ok := c.stages[i].model.(*doubleNAM); ok {
			d.dry.filled, d.right.filled = 0, 0
			d.resetFilters()
		}
	}
}
