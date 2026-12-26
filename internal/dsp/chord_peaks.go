package dsp

import "math"

// When the strings don't share a usable period, resolve individual low
// partials in past input. This never moves either playback head.
const (
	peakStride  = 16
	peakSize    = fftSize * 2
	peakWindow  = peakStride * peakSize // exactly pitchHistory
	peakGap     = 8 * downHop           // minimum time between full scans
	firstWindow = 20 * downHop          // 107 ms, before the first long jump at -2
	strumWindow = firstWindow - downHop
	peakRate    = 48000.0 / peakStride
	peakSpacing = peakRate / peakSize
	firstWeight = .54 // Hamming window and its coherent gain
)

var (
	peakWeights    = peakCosine(peakWindow, .5) // Hann
	firstWeights   = peakCosine(firstWindow, firstWeight)
	strumWeights   = peakCosine(strumWindow, firstWeight)
	halfGroupPhase = func() (w [fftSize]complex128) {
		for k := range w {
			w[k] = rotation(-math.Pi * float64(k) / peakSize)
		}
		return
	}()
)

func peakCosine(frames int, weight float64) (w [peakSize]float64) {
	n := frames / peakStride
	for i := range n {
		w[i] = (weight - (1-weight)*math.Cos(2*math.Pi*float64(i)/float64(n))) / peakStride
	}
	return
}

// Both arrays are completely overwritten on each scan. No signal state
// lives here, so a retarget only has to carry history and downState.
type peakScratch struct {
	x     [peakSize]complex128
	power [fftSize]float64
}

// One complex FFT carries the sum and difference of the two halves of
// each group. Conjugate symmetry separates the two real input spectra.
func (q *peakScratch) spectra(k int) (sum, difference complex128) {
	a, b := q.x[k], q.x[(-k)&(peakSize-1)]
	b = complex(real(b), -imag(b))
	return (a + b) * .5, (a - b) * (-.5i)
}

func peakPower(v complex128) float64 {
	return real(v)*real(v) + imag(v)*imag(v)
}

// Quadratic interpolation of the main lobe in log power.
func peakFrequency(k int, l, p, r float64) float64 {
	a, b := math.Log(max(l/p, 1e-12)), math.Log(max(r/p, 1e-12))
	return (float64(k) + .5*(a-b)/(a+b)) * peakSpacing
}

type chordPeaks struct {
	bin   [chordPartials]int
	hz    [chordPartials]float64
	power [chordPartials]float64
	count int
}

func (s *shifter) peaks(frames int) chordPeaks {
	weights := &peakWeights
	if frames == firstWindow {
		weights = &firstWeights
	} else if frames == strumWindow {
		weights = &strumWeights
	}
	// Keep the phase between adjacent groups of eight for resolving
	// aliases without a second scan or a larger transform.
	x := &s.scratch.x
	for i, w := range weights {
		var a, b float64
		for j := range peakStride / 2 {
			at := s.pos - i*peakStride - j
			a += float64(s.history[at&pitchMask])
			b += float64(s.history[(at-peakStride/2)&pitchMask])
		}
		x[i] = complex((a+b)*w, (a-b)*w)
	}
	transform(x[:], false)
	power := &s.scratch.power
	var total, largest float64
	for i := range power {
		v, _ := s.scratch.spectra(i)
		p := peakPower(v)
		power[i] = p
		total += p
		largest = max(largest, p)
	}
	var peaks chordPeaks
	// Ignore sub-bass and peaks more than about 25 dB below the strongest.
	// Reject cluttered spectra instead of filling the bank in frequency order.
	var explained float64
	for i := 10; i < fftSize-1; i++ {
		l, p, r := power[i-1], power[i], power[i+1]
		if p < largest*.003 || p <= l || p < r {
			continue
		}
		if peaks.count == chordPartials {
			return chordPeaks{}
		}
		peaks.hz[peaks.count] = peakFrequency(i, l, p, r)
		peaks.bin[peaks.count] = i
		peaks.power[peaks.count] = p / largest
		peaks.count++
		explained += p
	}
	// A full-window Hann sinusoid puts 48–67% of its power in the
	// strongest bin. Zero padding spreads power across more bins.
	if peaks.count < 2 || explained < .45*total*(float64(frames)/peakWindow) {
		return chordPeaks{}
	}
	return peaks
}

// The short waveform match suggests a period, not necessarily a note.
// Trust the normal adaptation rate if the strum supports it within one
// window bin, or a strong bass below the midpoint to its second harmonic.
func (p *chordPeaks) unresolvedBass(skip int) bool {
	if skip <= 0 {
		return false
	}
	hz := 48000. / float64(skip)
	for i, f := range p.hz[:p.count] {
		if math.Abs(f-hz) < 48000./strumWindow || (f < 1.5*hz && p.power[i] > .1) {
			return false
		}
	}
	return true
}

func (s *shifter) trackPeaks(skip int, poorSplice bool) {
	d := &s.onset
	// Use one shorter, zero-padded scan after a pick. Keep at least
	// eight hops between scans, including the first full-resolution one.
	window := peakWindow
	if d.frames < peakWindow {
		if d.scanned || d.frames < firstWindow {
			return
		}
		window = firstWindow
		if s.old-s.start >= downMaxTravel && s.lateBass() {
			window = strumWindow
		}
	}
	d.scanned = true
	d.frames = min(d.frames, peakWindow-peakGap)
	p := s.peaks(window)
	c := &d.chord
	if p.count == 0 {
		c.stop()
		return
	}
	if c.count == 0 || c.provisional {
		reprime := c.reprime && window == peakWindow
		advance, unfold := c.advance, c.unfold
		*c = chordBank{count: p.count}
		for i, hz := range p.hz[:p.count] {
			c.bins[i].hz = hz
		}
		// A forced jump leaves no steady hop for the new oscillators
		// to learn the incoming phases. Check the estimates before use.
		var fit float64
		var rising bool
		if window != peakWindow && s.old-s.start >= downMaxTravel {
			fit, rising = s.primePeaks(&p, window, false)
			if fit == 0 {
				if poorSplice && c.bridgeStrum(&p, window, skip) {
					c.start(s.drift)
					c.provisional = true
					c.lmsStep, c.settle = .002, firstWindow
				} else {
					c.count = 0
				}
				return
			}
		} else if reprime || advance != 0 {
			s.primePeaks(&p, window, reprime)
		}
		c.start(s.drift)
		c.unfold = unfold || reprime || advance != 0
		if advance != 0 {
			c.resumePhase(advance)
		}
		if window == strumWindow {
			c.startStrum(fit, rising, p.unresolvedBass(skip))
			if fit < .75 {
				c.inferBass(&p, skip)
				if c.inferredBass != 0 {
					s.addUpperPeaks()
				}
			}
		} else if fit > 0 {
			// A late bass may escape the level test. Finish the jump
			// before fading if the next scan finds one.
			c.hold = downHop
		}
		return
	}
	inferred := c.inferredBass
	c.inferredBass = 0
	// Keep phase estimates through small detuning and fading overtones.
	// Refine imprecise estimates without resetting the other voices.
	// Admit emerging overtones as the strings of a strum come in.
	// A new dominant peak or a full bank still forces reacquisition.
	for i, hz := range p.hz[:p.count] {
		if p.power[i] <= .05 {
			continue
		}
		dominant := p.power[i] >= .6
		// An inferred bass becoming dominant still needs reacquisition.
		j := c.matchPeak(hz)
		if j >= 0 && !(dominant && j+1 == inferred) {
			if math.Abs(hz-c.bins[j].hz) > .5 {
				c.tunePartial(j, hz)
			}
			continue
		}
		if c.count == chordPartials || dominant {
			// A dominant bass can still belong to the same strum.
			// Carry the other strings through the jump, then release
			// normally before the next scan.
			if dominant && hz < 200 && c.hold != 0 && c.age < peakWindow && c.release == 0 {
				c.releaseBass(&p, skip, inferred != 0)
			} else {
				c.stop()
			}
			return
		}
		c.addPeak(hz)
	}
	// A confirmed low note can keep the original bank alive. Allow
	// one more full scan for weak partials to separate before tuning
	// them. Strong peaks always get their slots first.
	if c.refineWeak {
		c.refineStrum(&p)
	}
	c.refineWeak = inferred != 0
	// Give low partials priority. Once the chord has settled, use spare
	// voices for upper partials that folded below the 1.5 kHz limit.
	if c.release != 0 {
		return
	}
	if c.unfold {
		// A replacement bank has a full window from the start. A
		// retained short bank needs longer to settle its low voices.
		if c.age >= peakWindow || (c.hold == 0 && c.age >= peakGap) {
			s.addUpperPeaks()
		}
		return
	}
	if c.age < peakWindow {
		return
	}
	first := c.count
	var bins [chordPartials]int
	for i, hz := range p.hz[:p.count] {
		if c.count == chordPartials {
			break
		}
		// For a partial between 1.5 and 3 kHz the halves are more
		// than a quarter cycle apart. The difference then dominates.
		k := p.bin[i]
		_, diff := s.scratch.spectra(k)
		if peakPower(diff) <= s.scratch.power[k] {
			continue
		}
		upper := peakRate - hz
		if c.matchPeak(upper) < 0 {
			bins[c.count] = k
			c.addPeak(upper)
		}
	}
	// Several silent voices starting together leave a large shared
	// prediction error at capacity. Let the bass settle first.
	if c.count == chordPartials && c.count-first >= 3 && c.age > c.settle {
		s.primeUpper(first, bins[first:c.count])
	}
}

// A real low partial can hide an upper one at the same folded bin.
// Recover the two half-group spectra and interleave them in frequency
// space. The upper image is A - exp(-i*pi*k/N)*B, mirrored at 3 kHz.
// This reuses the scan even when the low peak wins the power comparison.
func (s *shifter) addUpperPeaks() {
	c := &s.onset.chord
	if c.count == chordPartials {
		return
	}
	var power [fftSize]float64
	var largest float64
	for k := 1; k < fftSize; k++ {
		sum, diff := s.scratch.spectra(k)
		upper := ((sum + diff) - (sum-diff)*halfGroupPhase[k]) * .5
		power[k] = peakPower(upper)
		largest = max(largest, s.scratch.power[k])
	}
	for k := fftSize - 2; k > 1 && c.count < chordPartials; k-- {
		l, p, r := power[k-1], power[k], power[k+1]
		if p <= largest*.002 || p <= l || p < r {
			continue
		}
		hz := peakRate - peakFrequency(k, l, p, r)
		// With a short window and a newly inferred bass, only split
		// aliases that would contaminate an existing low voice.
		if c.inferredBass != 0 && c.matchPeak(peakRate-hz) < 0 {
			continue
		}
		if c.matchPeak(hz) < 0 {
			c.addPeak(hz)
		}
	}
}

func (c *chordBank) matchPeak(hz float64) int {
	for j := range c.count {
		if math.Abs(hz-c.bins[j].hz) < peakSpacing {
			return j
		}
	}
	return -1
}

func (c *chordBank) addPeak(hz float64) {
	j := c.count
	c.count++
	c.bins[j].old, c.bins[j].fresh, c.voices[j].ref = 1, 1, 1
	c.tunePartial(j, hz)
}
