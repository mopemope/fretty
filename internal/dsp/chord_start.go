package dsp

import "math"

// A high-to-low strum can add substantial energy near the first jump
// with little change in the energy of the first differences. Compare
// the last fifth of the scan with the middle (level) and start (slope).
// Keep the longer window for a broadband attack or a steady chord.
func (s *shifter) lateBass() bool {
	const segment = firstWindow / 5
	var recent, middle, slope, initialSlope float64
	for i := range segment {
		at := s.pos - i
		v := float64(s.history[at&pitchMask])
		m := float64(s.history[(at-2*segment)&pitchMask])
		d := v - float64(s.history[(at-1)&pitchMask])
		start := at - 4*segment
		e := float64(s.history[start&pitchMask]) - float64(s.history[(start-1)&pitchMask])
		recent += v * v
		middle += m * m
		slope += d * d
		initialSlope += e * e
	}
	return recent > 1.5*middle && slope < 2*initialSlope
}

// A shared period gives evenly spaced harmonics. Sample one cycle
// backwards from the old read head, so the unscaled inverse FFT gives
// their phases at that head. Only a newly acquired bank uses this.
func (s *shifter) primePeriod(period int) {
	c := &s.onset.chord
	x := s.scratch.x[:4*chordPartials]
	for j := range x {
		delay := s.old + float64(period*j)/float64(len(x))
		at := int(delay)
		f := delay - float64(at)
		a := float64(s.history[(s.pos-at)&pitchMask])
		b := float64(s.history[(s.pos-at-1)&pitchMask])
		x[j] = complex(a+f*(b-a), 0)
	}
	transform(x, true)
	for j := range c.count {
		c.voices[j].value = x[j+1] * complex(2./float64(len(x)), 0)
	}
}

// Reuse the first scan's complex bins. The input runs backwards, so
// conjugate each bin and undo the off-bin phase shift at the window
// center. The newest group represents the sample 7.5 frames in the past.
func (s *shifter) primePeaks(p *chordPeaks, frames int) (fit float64, rising bool) {
	scale := 2. * peakStride / (float64(frames) * firstWeight)
	const center = (peakStride - 1) / 2.
	const radians = 2 * math.Pi / 48000
	c := &s.onset.chord
	var value, step [chordPartials]complex128
	for i, hz := range p.hz[:p.count] {
		k := p.bin[i]
		bin, _ := s.scratch.spectra(k)
		offset := hz - float64(k)*peakSpacing
		value[i] = complex(real(bin)*scale, -imag(bin)*scale) * rotation(radians*offset*float64(frames)/2)
		step[i] = rotation(-radians * hz * peakStride)
		c.voices[i].value = value[i] * rotation(radians*hz*(center-s.old))
	}

	// Compare against the latest 1024 input samples at the scan rate.
	// Require a positive fit explaining at least half their energy. A
	// fading chord must not be brought back to its earlier level.
	var signal, prediction, dot float64
	for j := range 64 {
		var actual, estimate float64
		for k := range peakStride {
			actual += float64(s.history[(s.pos-j*peakStride-k)&pitchMask])
		}
		actual /= peakStride
		for i := range p.count {
			estimate += real(value[i])
			value[i] *= step[i]
		}
		signal += actual * actual
		prediction += estimate * estimate
		dot += actual * estimate
	}
	if dot <= 0 || dot*dot < .5*signal*prediction {
		return 0, false
	}
	gain := complex(min(1., dot/prediction), 0)
	for i := range p.count {
		c.voices[i].value *= gain
	}
	// Measure the explained energy and whether the predicted amplitude
	// falls at least a quarter short. Never boost the initial estimates.
	return dot * dot / (signal * prediction), .75*dot > prediction
}

func (c *chordBank) startStrum(fit float64, rising, unresolved bool) {
	c.hold = 4 * downHop
	switch {
	case fit < .75 && (rising || unresolved):
		// Learn cautiously while new strings enter, then restore normal
		// tracking after 80 ms, around the first full-resolution scan.
		c.settle, c.lmsStep = 15*downHop, .0015
		if !unresolved {
			// The first match already has bass support. Let a different
			// dominant note replace it one hop sooner.
			c.hold = 3 * downHop
		}
	case fit < .95 && unresolved:
		// A close fit can be trusted even without a matching bass peak.
		c.settle, c.lmsStep = peakWindow, .002
	}
}

// Above Nyquist at the scan rate, folding cancels the reversal of the
// input history. The half-group difference leads the center by a quarter
// cycle. Undo that rotation and use the Hann coherent gain of 1/2.
func (s *shifter) primeUpper(first int, bins []int) {
	const center = (peakStride - 1) / 2.
	const radians = 2 * math.Pi / 48000
	c := &s.onset.chord
	for i, k := range bins {
		_, diff := s.scratch.spectra(k)
		hz := c.bins[first+i].hz
		offset := peakRate - hz - float64(k)*peakSpacing
		angle := radians * (hz*(center-s.old) - offset*peakWindow/2)
		c.voices[first+i].value = diff * (-1i) * rotation(angle) * (4. / peakSize)
	}
	c.primedUpper = true
}
