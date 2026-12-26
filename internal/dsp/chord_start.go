package dsp

import "math"

// A shared period gives evenly spaced harmonics. Sample one cycle
// backwards from the old read head, so the unscaled inverse FFT gives
// their phases at that head. Only a newly acquired bank uses this.
func (s *shifter) primePeriod(period int) {
	c := &s.onset.chord
	x := s.scratch.x[0][:4*chordPartials]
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
func (s *shifter) primePeaks(p *chordPeaks) bool {
	const scale = 2. * peakStride / (firstWindow * firstWeight)
	const center = (peakStride - 1) / 2.
	const radians = 2 * math.Pi / 48000
	c := &s.onset.chord
	x := &s.scratch.x
	var value, step [chordPartials]complex128
	for i, hz := range p.hz[:p.count] {
		k := p.bin[i]
		bin := x[0][k] + peakRoots[k]*x[1][k]
		offset := hz - float64(k)*peakSpacing
		value[i] = complex(real(bin)*scale, -imag(bin)*scale) * rotation(radians*offset*firstWindow/2)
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
		return false
	}
	gain := complex(min(1., dot/prediction), 0)
	for i := range p.count {
		c.voices[i].value *= gain
	}
	return true
}
