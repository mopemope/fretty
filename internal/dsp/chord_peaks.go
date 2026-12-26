package dsp

import "math"

// When the strings don't share a usable period, resolve individual low
// partials in past input. This never moves either playback head.
const (
	peakStride  = 16
	peakSize    = fftSize * 2
	peakWindow  = peakStride * peakSize // exactly pitchHistory
	firstWindow = 20 * downHop          // 107 ms, before the first long jump at -2
	peakSpacing = 48000.0 / peakWindow
	firstWeight = .54 // Hamming window and its coherent gain
)

var (
	peakWeights  = peakCosine(peakWindow, .5) // Hann
	firstWeights = peakCosine(firstWindow, firstWeight)
)

func peakCosine(frames int, weight float64) (w [peakSize]float64) {
	n := frames / peakStride
	for i := range n {
		w[i] = (weight - (1-weight)*math.Cos(2*math.Pi*float64(i)/float64(n))) / peakStride
	}
	return
}

var peakRoots = func() (w [fftSize]complex128) {
	for i := range w {
		w[i] = rotation(-2 * math.Pi * float64(i) / peakSize)
	}
	return
}()

// Both arrays are completely overwritten on each scan. No signal state
// lives here, so a retarget only has to carry history and downState.
type peakScratch struct {
	x     [2][fftSize]complex128
	power [fftSize]float64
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
	}
	// Average groups of 16 samples for analysis only. Apply a cosine window,
	// then combine even and odd transforms for the lower half of a 512-point FFT.
	x := &s.scratch.x
	for i, w := range weights {
		var sum float64
		for j := range peakStride {
			sum += float64(s.history[(s.pos-i*peakStride-j)&pitchMask])
		}
		x[i%2][i/2] = complex(sum*w, 0)
	}
	transform(x[0][:], false)
	transform(x[1][:], false)
	power := &s.scratch.power
	var total, largest float64
	for i, w := range peakRoots {
		v := x[0][i] + w*x[1][i]
		p := real(v)*real(v) + imag(v)*imag(v)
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
		// Quadratic interpolation of the main lobe in log power.
		a, b := math.Log(max(l/p, 1e-12)), math.Log(max(r/p, 1e-12))
		peaks.hz[peaks.count] = (float64(i) + .5*(a-b)/(a+b)) * peakSpacing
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

func (s *shifter) trackPeaks() {
	d := &s.onset
	// Use one shorter, zero-padded scan after a pick. Keep at least
	// eight hops between scans, including the first full-resolution one.
	window := peakWindow
	const gap = 8 * downHop
	if d.frames < peakWindow {
		if d.scanned || d.frames < firstWindow {
			return
		}
		window = firstWindow
	}
	d.scanned = true
	d.frames = min(d.frames, peakWindow-gap)
	p := s.peaks(window)
	c := &d.chord
	if p.count == 0 {
		c.stop()
		return
	}
	if c.count == 0 {
		*c = chordBank{count: p.count}
		for i, hz := range p.hz[:p.count] {
			c.bins[i].hz = hz
		}
		// A forced jump leaves no steady hop for the new oscillators
		// to learn the incoming phases. Check the estimates before use.
		if window == firstWindow && s.old-s.start >= downMaxTravel && !s.primePeaks(&p) {
			c.count = 0
			return
		}
		c.start(s.drift)
		return
	}
	// Keep phase estimates through small detuning and fading overtones.
	// Refine imprecise estimates without resetting the other voices.
	// Admit emerging overtones as the strings of a strum come in.
	// A new dominant peak or a full bank still forces reacquisition.
	for i, hz := range p.hz[:p.count] {
		if p.power[i] <= .05 {
			continue
		}
		found := false
		for j := range c.count {
			if delta := math.Abs(hz - c.bins[j].hz); delta < peakSpacing {
				if delta > .5 {
					c.tunePartial(j, hz)
				}
				found = true
				break
			}
		}
		if found {
			continue
		}
		if c.count == chordPartials || p.power[i] >= .6 {
			c.stop()
			return
		}
		j := c.count
		c.count++
		c.bins[j].old, c.bins[j].fresh, c.voices[j].ref = 1, 1, 1
		c.tunePartial(j, hz)
	}
}
