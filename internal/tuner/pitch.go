// Package tuner estimates one periodic pitch in a 48 kHz mono signal.
package tuner

import (
	"math"
	"time"
)

const (
	Window     = 3072
	Hop        = 1920
	MaxAge     = 250 * time.Millisecond
	maxLag     = 768 // leave neighbors for the lowest accepted pitch (65 Hz)
	comparison = Window - maxLag
	minRMS     = .001 // -60 dBFS after DC removal
	threshold  = .10  // YIN absolute threshold, reject ambiguous windows

	minPeriod       = 48000.0 / 1400
	maxPeriod       = 48000.0 / 65
	octaveTolerance = .01 // fraction of twice the interpolated period
	minDrop         = .01
	maxRatio        = .5
	edgeWindow      = .001 // samples
)

// A zero Pitch means no reliable fundamental.
type Pitch struct {
	Note      string
	Hz, Cents float64
}

type Reading struct {
	Pitch
	Generation uint64
	At         time.Time
}

func note(hz float64) Pitch {
	midi := 69 + 12*math.Log2(hz/440)
	nearest := int(math.Round(midi))
	names := [...]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	return Pitch{names[nearest%12] + string(rune('0'+nearest/12-1)), hz, 100 * (midi - float64(nearest))}
}

// Detect uses YIN steps 2–5 (de Cheveigné & Kawahara, 2002).
// Keep the first deep CMNDF minimum unless a much clearer minimum
// near twice its period indicates a dominant second harmonic.
func Detect(x *[Window]float32) Pitch {
	var sum, power float64
	for _, v := range x {
		f := float64(v)
		sum += f
		power += f * f
	}
	if !(power-sum*sum/Window >= Window*minRMS*minRMS) {
		return Pitch{}
	}
	var total, left, mid float64
	prev, norm := 1., 1.
	var firstPeriod, firstNorm float64
	limit := maxLag
	for lag := 1; lag <= limit; lag++ {
		var d float64
		for i, v := range x[:comparison] {
			delta := float64(v) - float64(x[i+lag])
			d += delta * delta
		}
		total += d
		if total == 0 {
			return Pitch{}
		}
		next := d * float64(lag) / total
		if norm < threshold && norm < prev && norm <= next {
			period := interpolate(lag-1, left, mid, d)
			if math.Abs(period-minPeriod) <= edgeWindow {
				period = refinePeriod(x, period, minPeriod)
			} else if math.Abs(period-maxPeriod) <= edgeWindow {
				period = refinePeriod(x, period, maxPeriod)
			}
			depth := minimum(prev, norm, next)
			if firstPeriod == 0 {
				if !inRange(period) {
					return Pitch{}
				}
				firstPeriod, firstNorm = period, depth
				// CMNDF is nonnegative. Skip impossible corrections.
				target := 2 * period
				if depth < minDrop || target*(1-octaveTolerance) > maxPeriod {
					break
				}
				// Allow one sample for interpolation and one for the right neighbor.
				limit = min(maxLag, int(target*(1+octaveTolerance))+2)
			} else if firstNorm-depth >= minDrop && depth <= firstNorm*maxRatio &&
				nearDouble(firstPeriod, period) {
				return note(48000 / period)
			}
		}
		left, mid = mid, d
		prev, norm = norm, next
	}
	if firstPeriod != 0 {
		return note(48000 / firstPeriod)
	}
	return Pitch{}
}

func nearDouble(first, period float64) bool {
	target := 2 * first
	return inRange(period) && math.Abs(period-target) <= target*octaveTolerance
}

func inRange(period float64) bool {
	return period >= minPeriod && period <= maxPeriod
}

func interpolate(lag int, left, mid, right float64) float64 {
	curvature := left - 2*mid + right
	if curvature <= 0 {
		return 0
	}
	offset := (left - right) / (2 * curvature)
	if math.Abs(offset) > 1 {
		return 0
	}
	return float64(lag) + offset
}

// Compare the vertices of the CMNDF parabolas. Comparing integer samples
// alone favors a doubled period when the first falls between samples.
func minimum(left, mid, right float64) float64 {
	slope := (right - left) / 2
	curvature := (left - mid) + (right - mid)
	return max(0, mid-slope*slope/(2*curvature))
}

// Near the cutoffs a parabolic fit can land on the wrong side of the
// boundary. Estimate the remaining shift by least squares against the
// signal slope, sampling the delayed waveform by six-point Lagrange interpolation.
func refinePeriod(x *[Window]float32, period, edge float64) float64 {
	start := int(edge) - 2
	var weights [6]float64
	for i := range weights {
		weights[i] = 1
		for j := range weights {
			if i != j {
				weights[i] *= (edge - float64(start+j)) / float64(i-j)
			}
		}
	}
	var cross, power float64
	for i := 1; i < comparison; i++ {
		diff := float64(x[i])
		for j, w := range weights {
			diff -= w * float64(x[i+start+j])
		}
		slope := (float64(x[i+1]) - float64(x[i-1])) / 2
		cross += diff * slope
		power += slope * slope
	}
	if power == 0 {
		return period
	}
	shift := cross / power
	if math.Abs(shift) > edgeWindow {
		return period
	}
	if math.Abs(shift) < 1e-7 {
		return edge
	}
	return edge + shift
}
