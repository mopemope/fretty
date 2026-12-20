package dsp

import "math"

// A long chord period is useful for analysis but waiting for it to
// accumulate in the delay line makes the guitar feel late. Track a
// harmonic series in the already shifted signal instead. Predict how
// each partial rotates at a short forward jump, subtract that prediction
// and add back the continuous partial. The residual (including pick noise)
// still comes from the short delay line.
type chordBank struct {
	period, ratio float64
	age, release  int
	moving        bool
	bins          [32]chordPartial
}

type chordPartial struct {
	value, step, block complex128 // continuous oscillator and its rotations
	old, fresh         complex128 // phase of the two reads relative to that oscillator
	prev               complex128
	energy, phase      float64
}

func rotation(angle float64) complex128 {
	sn, cs := math.Sincos(angle)
	return complex(cs, sn)
}

func (c *chordBank) stop() {
	if c.period != 0 && c.release == 0 {
		c.release = downHop
	}
}

func (c *chordBank) follow(period int, drift float64) {
	*c = chordBank{period: float64(period)}
	for i := range c.bins {
		c.bins[i].old, c.bins[i].fresh = 1, 1
	}
	c.retune(drift)
}

// Keep phases continuous when the player switches between -1 and -2.
func (c *chordBank) retune(drift float64) {
	if c.period == 0 {
		return
	}
	c.ratio = 1 - drift
	for i := range c.bins {
		b := &c.bins[i]
		angle := 2 * math.Pi * float64(i+1) * c.ratio / c.period
		b.step, b.block = rotation(angle), rotation(angle*downHop)
		b.energy, b.phase = 0, 0
	}
	c.age = 0
}

func (c *chordBank) jump(skip float64) {
	if c.period == 0 {
		return
	}
	c.moving = skip != 0
	for i := range c.bins {
		b := &c.bins[i]
		b.old = b.fresh
		// Real chords have slightly detuned partials. Estimate the phase
		// error per hop after acquisition, weighting by partial energy.
		if c.age >= 4*downHop {
			expected := b.prev * b.block
			b.phase = b.phase*.85 + imag(b.value*complex(real(expected), -imag(expected)))
			b.energy = b.energy*.85 + real(b.value)*real(b.value) + imag(b.value)*imag(b.value)
		}
		b.prev = b.value
		if skip != 0 {
			omega := 2 * math.Pi * float64(i+1) / c.period
			if b.energy > 0 {
				omega += max(-.5, min(.5, b.phase/b.energy)) / (downHop * c.ratio)
			}
			b.fresh *= rotation(omega * skip)
		}
	}
}

func (c *chordBank) sample(x, w float32) float32 {
	c.age++
	var pred, out float64
	for i := range c.bins {
		b := &c.bins[i]
		r := b.old
		if c.moving {
			r += complex(float64(w), 0) * (b.fresh - b.old)
		}
		pred += real(b.value * r)
		out += real(b.value)
	}
	// LMS update. Each phase reference has magnitude at most one,
	// so the step times the total reference energy is at most 0.096.
	e := float64(x) - pred
	for i := range c.bins {
		b := &c.bins[i]
		r := b.old
		if c.moving {
			r += complex(float64(w), 0) * (b.fresh - b.old)
		}
		b.value = (b.value + complex(e*.003, 0)*complex(real(r), -imag(r))) * b.step
	}
	correction := out - pred
	if c.release > 0 {
		c.release--
		correction *= float64(c.release) / downHop
		if c.release == 0 {
			c.period = 0
		}
	}
	return float32(float64(x) + correction)
}
