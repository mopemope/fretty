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

// Reuse the current scan's complex bins. The input runs backwards, so
// conjugate each bin and undo the off-bin phase shift at the window
// center. The newest group represents the sample 7.5 frames in the past.
func (s *shifter) primePeaks(p *chordPeaks, frames int, reprime bool) (fit float64, rising bool) {
	scale := 2. * peakStride / (float64(frames) * firstWeight)
	if frames == peakWindow {
		scale = 4. / peakSize // Hann coherent gain of 1/2
	}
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
		// A full scan can still start tracking from silence.
		clear(c.voices[:p.count])
		return 0, false
	}
	gain := complex(min(1., dot/prediction), 0)
	if reprime {
		// After a release leave headroom for the live estimate.
		gain *= .75
	}
	for i := range p.count {
		c.voices[i].value *= gain
	}
	// Measure the explained energy and whether the predicted amplitude
	// falls at least a quarter short. Never boost the initial estimates.
	return dot * dot / (signal * prediction), .75*dot > prediction
}

// A rejected short scan supplies frequencies only. A long splice is
// usually tolerable unless several late strings are still missing.
// Infer them only from a strong octave and third harmonic in the scan.
func (c *chordBank) bridgeStrum(p *chordPeaks, window, skip int) bool {
	short := 2*skip < downMaxTravel
	if !short && window != firstWindow {
		return false
	}
	for i, hz := range p.hz[:p.count] {
		bass := hz / 2
		if bass < 48000./downMaxTravel || bass >= 200 || p.power[i] < .1 {
			continue
		}
		j := c.matchPeak(3 * bass)
		if j < 0 || j >= p.count || p.power[j] < .0625 {
			continue
		}
		bass = p.hz[j] / 3
		if c.count < chordPartials && c.matchPeak(bass) < 0 {
			// start will initialize all voices at the playback ratio.
			c.bins[c.count].hz = bass
			c.count++
		}
	}
	return short || c.count-p.count >= 2
}

// The full scan replaces the provisional frequencies. Its estimates
// refer to the current read head. Keep that prediction intact while
// undoing the accumulated jumps in the continuous output.
func (c *chordBank) resumePhase(advance float64) {
	for i := range c.count {
		b := &c.bins[i]
		b.fresh = rotation(2 * math.Pi * b.hz * advance / 48000)
		c.voices[i].value *= complex(real(b.fresh), -imag(b.fresh))
	}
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

// One overtone alone is ambiguous in a chord. Require strong second
// and third harmonics before using a waveform match as a fundamental.
func (p *chordPeaks) supportedFundamental(skip int) float64 {
	if skip <= 0 {
		return 0
	}
	f := 48000. / float64(skip)
	var second, third bool
	for i, hz := range p.hz[:p.count] {
		if p.power[i] >= .1 {
			second = second || math.Abs(hz-2*f) < peakSpacing
			third = third || math.Abs(hz-3*f) < peakSpacing
		}
	}
	if second && third {
		return f
	}
	return 0
}

// A late string can have barely one cycle in the first window. Look
// below the matched note for a missing bass with a clear octave and fifth.
func (c *chordBank) inferBass(p *chordPeaks, skip int) {
	fundamental := p.supportedFundamental(skip)
	if fundamental == 0 {
		return
	}
	for i, hz := range p.hz[:p.count] {
		bass := hz / 2
		if bass >= fundamental-peakSpacing {
			break
		}
		if bass < 48000./downMaxTravel-peakSpacing || p.power[i] < .1 || c.matchPeak(bass) >= 0 {
			continue
		}
		fifth := 1.5 * bass
		j := c.matchPeak(fifth)
		if j < 0 || p.power[j] < .05 || math.Abs(p.hz[j]-fifth) >= peakSpacing/2 {
			continue
		}
		// Reuse only a weak estimate within the Hamming main lobe.
		// Keep its complex value at the read head, leaving the other
		// strings and the measured fit intact.
		best, distance := -1, 2.*48000/strumWindow
		for k, f := range p.hz[:p.count] {
			if delta := math.Abs(f - bass); delta < distance && p.power[k] < .1 {
				best, distance = k, delta
			}
		}
		if best >= 0 {
			c.tunePartial(best, bass)
			c.inferredBass = best + 1
			if c.count < chordPartials && c.matchPeak(fundamental) < 0 {
				c.addPeak(fundamental)
			}
			return
		}
	}
}

func (c *chordBank) releaseBass(p *chordPeaks, skip int, inferred bool) {
	hold := c.hold
	switch {
	case inferred:
		// Carry the provisional estimate through the jump. Fade it
		// before the next scan and use that scan to recover phase.
		hold = 4*downHop + downHop/2
		c.reprime = true
	case c.hold == downHop:
		// An early rescan can find a dominant string while the others
		// are still entering. Use the time left in the initial window,
		// reserving a hop for the fade even at the shortest scan gap.
		hold = max(downHop, min(peakGap-downHop, peakWindow-peakGap-c.age))
		f := p.supportedFundamental(skip)
		if f != 0 && c.matchPeak(2*f) >= 0 && c.matchPeak(3*f) >= 0 {
			hold = max(hold, 3*downHop)
			c.reprime = c.age+hold > peakWindow-peakGap
		}
	}
	c.release = hold + downHop
}

func (c *chordBank) refineStrum(p *chordPeaks) {
	// Give the new voices one scan interval to share the error before
	// returning to normal adaptation.
	c.unfold = true
	c.lmsStep, c.settle = .0027, c.age+peakGap
	// The short Hamming scan can displace a weak peak by more than
	// one bin. Keep the phase of the nearest voice within two bins.
	// If it's already in use, don't split it into competing voices.
	var used [chordPartials]bool
	for i, hz := range p.hz[:p.count] {
		if p.power[i] > .05 {
			if j := c.matchPeak(hz); j >= 0 {
				used[j] = true
			}
		}
	}
	for i, hz := range p.hz[:p.count] {
		if p.power[i] > .05 {
			continue
		}
		best, distance := -1, 2*peakSpacing
		for j := range c.count {
			if delta := math.Abs(c.bins[j].hz - hz); delta < distance {
				best, distance = j, delta
			}
		}
		if best < 0 {
			if c.count < chordPartials {
				used[c.count] = true
				c.addPeak(hz)
			}
		} else if !used[best] {
			used[best] = true
			if distance > .5 {
				// Nearby partials can pull a weak peak off center even
				// in the full window. Retain a quarter of the old estimate.
				b := &c.bins[best]
				target := hz + .25*(b.hz-hz)
				// If two distant voices bracket this peak, don't move
				// one while the new voices are still learning phase.
				if distance > 1.5*peakSpacing && c.bracketed(hz) {
					// Discard the ambiguous frequency error immediately.
					b.energy, b.phase = 0, 0
					b.pendingHz = target
				} else {
					c.tunePartial(best, target)
				}
			}
		}
	}
}

func (c *chordBank) bracketed(hz float64) bool {
	var below, above bool
	for i := range c.count {
		delta := c.bins[i].hz - hz
		if math.Abs(delta) < 3*peakSpacing {
			below = below || delta < 0
			above = above || delta > 0
		}
	}
	return below && above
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
