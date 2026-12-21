package dsp

import "math"

// When the strings don't share a usable period, resolve individual low
// partials in past input. This never moves either playback head.
const (
	peakStride  = 16
	peakSize    = fftSize * 2
	peakWindow  = peakStride * peakSize // exactly pitchHistory
	peakSpacing = 48000.0 / peakWindow
)

var peakWeights = func() (w [peakSize]float64) {
	for i := range w {
		w[i] = (.5 - .5*math.Cos(2*math.Pi*float64(i)/peakSize)) / peakStride
	}
	return
}()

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
	hz    [chordPartials]float64
	power [chordPartials]float64
	count int
}

func (s *shifter) peaks() chordPeaks {
	// Average groups of 16 samples for analysis only. Apply a Hann window,
	// then combine even and odd transforms for the lower half of a 512-point FFT.
	x := &s.scratch.x
	for i, w := range peakWeights {
		var sum float64
		for j := range peakStride {
			sum += float64(s.history[(s.pos-i*peakStride-j)&pitchMask])
		}
		x[i%2][i/2] = complex(sum*w, 0)
	}
	transform(&x[0], false)
	transform(&x[1], false)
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
		// Quadratic interpolation of the Hann main lobe in log power.
		a, b := math.Log(max(l/p, 1e-12)), math.Log(max(r/p, 1e-12))
		peaks.hz[peaks.count] = (float64(i) + .5*(a-b)/(a+b)) * peakSpacing
		peaks.power[peaks.count] = p / largest
		peaks.count++
		explained += p
	}
	// A Hann-windowed sinusoid puts 48–67% of its power in the
	// strongest bin. Require a similar concentration across the chord.
	if peaks.count < 2 || explained < .45*total {
		return chordPeaks{}
	}
	return peaks
}

func (s *shifter) trackPeaks() {
	d := &s.onset
	if d.frames < peakWindow {
		return
	}
	// Leave at least eight hops between scans, even on noise.
	d.frames -= 8 * downHop
	p := s.peaks()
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
		c.start(s.drift)
		return
	}
	// Keep phase estimates through small detuning and fading overtones.
	// Reacquire if a strong new partial appears outside the tracked bins.
	for i, hz := range p.hz[:p.count] {
		if p.power[i] <= .05 {
			continue
		}
		found := false
		for j := range c.count {
			if math.Abs(hz-c.bins[j].hz) < peakSpacing {
				found = true
				break
			}
		}
		if !found {
			c.stop()
			return
		}
	}
}
