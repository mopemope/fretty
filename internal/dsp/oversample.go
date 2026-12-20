package dsp

import "math"

const namDelay = 48

// The two models each advance exactly once per 48 kHz frame.
// Split the 96 kHz half-band FIR into its even and odd taps.
type doubleNAM struct {
	even, odd namProcessor
	up, down  phaseHistory
	evenDelay laneState
	taps      [namDelay]float32
	alignedDry
	phase [512]float32
}

func halfBand() []float32 {
	// 97-tap Blackman-windowed half-band filter. Two 48-sample delays
	// at 96 kHz give a combined latency of 48 base-rate samples.
	h := make([]float32, 2*namDelay+1)
	for i := range h {
		n := i - namDelay
		if n == 0 {
			h[i] = .5
		} else if n%2 != 0 {
			a := math.Pi * float64(n)
			h[i] = float32(math.Sin(a/2) / a * (.42 + .5*math.Cos(a/namDelay) + .08*math.Cos(2*a/namDelay)))
		}
	}
	return h
}

func newDoubleNAM(even, odd namProcessor, merged bool) *doubleNAM {
	h := halfBand()
	d := &doubleNAM{even: even, odd: odd}
	for i := range d.taps {
		d.taps[i] = h[2*i+1]
	}
	d.evenDelay.delay = make([]float32, namDelay/2)
	d.alignedDry.init(merged)
	return d
}

// Mirroring keeps the 48 most recent base-rate samples contiguous,
// newest first, including when the write position wraps.
type phaseHistory struct {
	samples [2 * namDelay]float32
	pos     int
}

func (h *phaseHistory) push(x float32) {
	if h.pos == 0 {
		h.pos = namDelay
	}
	h.pos--
	h.samples[h.pos], h.samples[h.pos+namDelay] = x, x
}

func (h *phaseHistory) window() *[namDelay]float32 {
	return (*[namDelay]float32)(h.samples[h.pos:])
}

// Process receives at most 512 frames from chain.process.
func (p *doubleNAM) Process(in, x []float32) {
	y := p.phase[:len(x)]
	for i, v := range in {
		// Zero insertion leaves just the center tap on the even phase.
		scaled := 2 * v
		if !finite(scaled) {
			x[0] = float32(math.NaN())
			return
		}
		p.up.push(scaled)
		h := p.up.window()
		x[i] = .5 * h[namDelay/2]
		var sum float64
		for j, k := range &p.taps {
			sum += float64(k) * float64(h[j])
		}
		y[i] = float32(sum)
		if !finite(y[i]) {
			x[0] = float32(math.NaN())
			return
		}
	}
	p.even.Process(x, x)
	p.odd.Process(y, y)
	for i, v := range x {
		if !finite(v) || !finite(y[i]) {
			x[0] = float32(math.NaN())
			return
		}
		// Keep only output 2n. Odd tap 2j+1 uses odd[n-j-1], so push
		// odd[n] after the dot product. Preserve the original addition order.
		h := p.down.window()
		var sum float64
		for j := 0; j < namDelay/2; j++ {
			sum += float64(p.taps[j]) * float64(h[j])
		}
		sum += .5 * float64(p.evenDelay.push(v))
		for j := namDelay / 2; j < namDelay; j++ {
			sum += float64(p.taps[j]) * float64(h[j])
		}
		x[i] = float32(sum)
		p.down.push(y[i])
	}
}

type resampledNAM interface {
	namProcessor
	alignDry([]float32, []float32, []float32, bool)
	resetFilters()
	resetDry()
}

type alignedDry struct{ dry, right laneState }

func (d *alignedDry) init(merged bool) {
	d.dry.delay = make([]float32, namDelay)
	if merged {
		d.right.delay = make([]float32, namDelay)
	}
}

func (d *alignedDry) resetDry() { d.dry.filled, d.right.filled = 0, 0 }

// Keep the dry histories running even at full wet and during block bypass.
// Average the original stereo input before replacing R with its delayed dry.
func (p *alignedDry) alignDry(x, right, dry []float32, bypass bool) {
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
	p.up, p.down = phaseHistory{}, phaseHistory{}
	p.evenDelay.filled = 0
}

func (c *chain) resetOversampling() {
	c.bypassDelay.filled = 0
	for i := range c.stages {
		if d := c.stages[i].resampler; d != nil {
			d.resetDry()
			d.resetFilters()
		}
	}
}
