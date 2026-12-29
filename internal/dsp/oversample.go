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
	sum   firSums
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

// Reserve a group without advancing past the end of the mirrored ring.
// Leave the mirror intact until the oldest output has used its history.
func phaseGroup(pos, remaining int) (int, int) {
	if pos == 0 {
		pos = namDelay
	}
	n := firGroup(min(pos, remaining))
	return pos - n, n
}

func (h *phaseHistory) reserve(remaining int) ([]float32, int) {
	pos, n := phaseGroup(h.pos, remaining)
	h.pos = pos
	return h.samples[pos : pos+namDelay+n], n
}

// Process receives at most 512 frames from chain.process.
func (p *doubleNAM) Process(in, x []float32) {
	y := p.phase[:len(x)]
	for i := 0; i < len(in); {
		h, n := p.up.reserve(len(in) - i)
		for j, v := range in[i : i+n] {
			scaled := 2 * v
			if !finite(scaled) {
				x[0] = float32(math.NaN())
				return
			}
			h[n-1-j] = scaled
		}
		clear(p.sum[:n])
		p.sum.add(n, p.taps[:], h)
		for j := range n {
			// Zero insertion leaves just the center tap on the even phase.
			x[i+j] = .5 * h[namDelay/2+n-1-j]
			y[i+j] = float32(p.sum[n-1-j])
			if !finite(y[i+j]) {
				x[0] = float32(math.NaN())
				return
			}
		}
		copy(h[namDelay:], h[:n])
		i += n
	}
	p.even.Process(x, x)
	p.odd.Process(y, y)
	for i := 0; i < len(x); {
		h, n := p.down.reserve(len(x) - i)
		for j, v := range y[i : i+n] {
			if !finite(v) || !finite(x[i+j]) {
				x[0] = float32(math.NaN())
				return
			}
			h[n-1-j] = v
		}
		// Keep output 2k. Odd tap 2j+1 uses odd[k-j-1], so skip the
		// newest sample. Add the delayed even phase between the two
		// halves to preserve the original float64 addition order.
		clear(p.sum[:n])
		p.sum.add(n, p.taps[:namDelay/2], h[1:])
		for j, v := range x[i : i+n] {
			p.sum[n-1-j] += .5 * float64(p.evenDelay.push(v))
		}
		p.sum.add(n, p.taps[namDelay/2:], h[1+namDelay/2:])
		for j := range n {
			x[i+j] = float32(p.sum[n-1-j])
		}
		copy(h[namDelay:], h[:n])
		i += n
	}
}

type resampledNAM interface {
	namProcessor
	alignDry([]float32, []float32, []float32, int)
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
func (p *alignedDry) alignDry(x, right, dry []float32, wetFrames int) {
	for i, l := range x {
		dry[i] = p.dry.push(l)
		if p.right.delay != nil {
			r := right[i]
			right[i] = p.right.push(r)
			x[i] = float32((float64(l) + float64(r)) * .5)
		}
		if i >= wetFrames {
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

// DriveDelay is the Drive contribution to OversampleDelay.
func (c *Controls) DriveDelay() int { return c.driveDelay }

func (c *chain) resetOversampling() {
	if c.driveHQ != nil {
		c.driveHQ.delay.filled = 0
	}
	c.bypassDelay.filled = 0
	for i := range c.stages {
		if d := c.stages[i].resampler; d != nil {
			d.resetDry()
			d.resetFilters()
		}
	}
}
