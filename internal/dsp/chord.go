package dsp

import "math"

const chordPartials = 32 // processed in groups of four

// A long chord period is useful for analysis but waiting for it to
// accumulate in the delay line makes the guitar feel late. Track the
// partials in the already shifted signal instead. Predict how
// each partial rotates at a short forward jump, subtract that prediction
// and add back the continuous partial. The residual (including pick noise)
// still comes from the short delay line.
type chordBank struct {
	period, ratio       float64 // zero period with active bins means independent peaks
	lmsStep             float64
	count, age, release int
	settle, hold        int // initial adaptation and pre-release hold, in samples
	inferredBass        int // one-based index until the first full scan
	moving, primedUpper bool
	refineWeak, reprime bool // one-shot decisions for the next full scan
	unfold, provisional bool
	advance             float64 // cumulative read jumps during provisional tracking
	bins                [chordPartials]chordPartial
	voices              [chordPartials]chordVoice
}

// Keep the per-sample data together. The tracking estimates below
// are only needed at hop boundaries.
type chordVoice struct {
	value, step, ref complex128
}

type chordPartial struct {
	block             complex128
	old, fresh        complex128 // phase of the two reads relative to that oscillator
	prev              complex128
	hz, energy, phase float64
	pendingHz         float64 // delayed retune of an ambiguous weak peak
}

func rotation(angle float64) complex128 {
	sn, cs := math.Sincos(angle)
	return complex(cs, sn)
}

func (c *chordBank) cancelStrum() {
	c.refineWeak, c.reprime = false, false
	c.unfold, c.provisional, c.advance = false, false, 0
}

func (c *chordBank) stop() {
	// Quiet input or a new pick cancels any hold without restarting a fade.
	c.cancelStrum()
	c.hold = 0
	if c.count != 0 && (c.release == 0 || c.release > downHop) {
		c.release = downHop
	}
}

func (c *chordBank) follow(period int, drift float64) {
	*c = chordBank{period: float64(period), count: chordPartials}
	for i := range c.count {
		c.bins[i].hz = 48000 * float64(i+1) / c.period
	}
	c.start(drift)
}

func (c *chordBank) start(drift float64) {
	for i := range c.count {
		c.bins[i].old, c.bins[i].fresh, c.voices[i].ref = 1, 1, 1
	}
	c.retune(drift)
}

// Keep phases continuous when the player switches between -1 and -2.
func (c *chordBank) retune(drift float64) {
	c.cancelStrum()
	if c.count == 0 {
		return
	}
	c.ratio = 1 - drift
	for i := range c.count {
		c.tunePartial(i, c.bins[i].hz)
	}
	c.age, c.settle, c.hold = 0, 0, 0
	c.inferredBass = 0
	c.lmsStep = c.adaptationStep()
}

// Once the initial estimate has settled, only the bank can change
// the adaptation step. All changes occur at hop boundaries.
func (c *chordBank) adaptationStep() float64 {
	if c.period == 0 && c.count == chordPartials {
		// Independent peaks can share energy with nearby untracked
		// partials. Reduce the update for their common error at capacity.
		if c.primedUpper {
			return .00225
		}
		return .0024
	}
	return .003
}

func (c *chordBank) tunePartial(i int, hz float64) {
	b := &c.bins[i]
	b.hz, b.pendingHz = hz, 0
	angle := 2 * math.Pi * hz * c.ratio / 48000
	c.voices[i].step, b.block = rotation(angle), rotation(angle*downHop)
	b.energy, b.phase = 0, 0
}

func (c *chordBank) jump(skip float64) {
	if c.count == 0 {
		return
	}
	c.moving = skip != 0
	if c.provisional {
		c.advance += skip
	}
	if c.age >= c.settle {
		c.lmsStep = c.adaptationStep()
	}
	for i := range c.count {
		b := &c.bins[i]
		v := &c.voices[i]
		if b.pendingHz != 0 && c.unfold && c.age >= c.settle {
			c.tunePartial(i, b.pendingHz)
		}
		b.old = b.fresh
		v.ref = b.old
		// Real chords have slightly detuned partials. Estimate the phase
		// error per hop after acquisition, weighting by partial energy.
		if c.age >= 4*downHop {
			expected := b.prev * b.block
			b.phase = b.phase*.85 + imag(v.value*complex(real(expected), -imag(expected)))
			b.energy = b.energy*.85 + real(v.value)*real(v.value) + imag(v.value)*imag(v.value)
		}
		b.prev = v.value
		if skip != 0 {
			omega := 2 * math.Pi * b.hz / 48000
			if b.energy > 0 {
				omega += max(-.5, min(.5, b.phase/b.energy)) / (downHop * c.ratio)
			}
			b.fresh *= rotation(omega * skip)
		}
	}
}

func (v *chordVoice) predict(pred, out float64) (float64, float64) {
	return pred + real(v.value*v.ref), out + real(v.value)
}

func (v *chordVoice) adapt(gain float64) {
	v.value = (v.value + complex(gain*real(v.ref), -gain*imag(v.ref))) * v.step
}

func (c *chordBank) sample(x, w float32) float32 {
	c.age++
	// Both the prediction and its LMS update use the same reference.
	// Between jumps it is constant for the entire hop.
	if c.moving {
		for i := range c.count {
			b := &c.bins[i]
			delta := b.fresh - b.old
			c.voices[i].ref = b.old + complex(float64(w)*real(delta), float64(w)*imag(delta))
		}
	}
	// Unroll in groups of four in the original order. Unused voices in
	// the final group stay zero because start uses a fresh bank.
	var pred, out float64
	for i := 0; i < c.count; i += 4 {
		pred, out = c.voices[i].predict(pred, out)
		pred, out = c.voices[i+1].predict(pred, out)
		pred, out = c.voices[i+2].predict(pred, out)
		pred, out = c.voices[i+3].predict(pred, out)
	}
	// LMS update. Each phase reference has magnitude at most one,
	// so the step times the total reference energy is at most 0.096.
	gain := (float64(x) - pred) * c.lmsStep
	for i := 0; i < c.count; i += 4 {
		c.voices[i].adapt(gain)
		c.voices[i+1].adapt(gain)
		c.voices[i+2].adapt(gain)
		c.voices[i+3].adapt(gain)
	}
	correction := out - pred
	if c.release > 0 {
		c.release--
		if c.release < downHop {
			correction *= float64(c.release) / downHop
		}
		if c.release == 0 {
			c.period, c.count = 0, 0
		}
	}
	return float32(float64(x) + correction)
}
