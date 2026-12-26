// Package tuner estimates one periodic pitch in a 48 kHz mono signal.
package tuner

import (
	"math"
	"strconv"
	"time"
)

const (
	DefaultA4 = 440
	MinA4     = 430
	MaxA4     = 450

	Window     = 3120 // 65 ms at 48 kHz, retaining 2304 comparison samples
	Hop        = 1920
	MaxAge     = 250 * time.Millisecond
	minHz      = 60  // allow a flat C2 even at A4=430
	maxLag     = 816 // include the octave tolerance and interpolation neighbors
	comparison = Window - maxLag
	minRMS     = .001 // -60 dBFS after DC removal
	threshold  = .10  // YIN absolute threshold, reject ambiguous windows

	minPeriod       = 48000.0 / 1400
	maxPeriod       = 48000.0 / minHz
	octaveTolerance = .01 // fraction of twice the interpolated period
	minDrop         = .01
	maxRatio        = .5
	edgeWindow      = .003 // relative to the cutoff
	lowEdgeWindow   = .004 // low C decay can shift the first valley by 0.34%
)

// A zero Pitch means no reliable fundamental.
type Pitch struct {
	Note      string
	Hz, Cents float64
}

// InputLevel describes the analysis window, independent of output mute and
// of the peak meter, which can cover a different time interval.
type InputLevel uint8

const (
	Unmeasured InputLevel = iota
	Silent
	Weak
	Present
)

// History holds preceding measurements from one uninterrupted stream,
// newest first. Seven 40 ms hops cover MaxAge. Zero Hz records a failed detection.
type History [7]struct {
	Level     InputLevel
	At        time.Time
	Hz        float64
	Candidate float64
}

type Reading struct {
	Candidate float64  // alternative fundamental in Hz for locked strings only
	Previous  *History // immutable worker snapshot, nil for standalone readings
	Pitch
	Level      InputLevel
	Generation uint64
	At         time.Time
}

func midiAt(hz float64, a4 int) float64 {
	return 69 + 12*math.Log2(hz/float64(a4))
}

// NoteName returns the chromatic name of a MIDI note.
func NoteName(midi int) string {
	if midi < 0 || midi > 127 {
		return ""
	}
	names := [...]string{"C", "C#", "D", "D#", "E", "F", "F#", "G", "G#", "A", "A#", "B"}
	return names[midi%12] + strconv.Itoa(midi/12-1)
}

// PitchAt labels a measured frequency without changing the measurement.
func PitchAt(hz float64, a4 int) Pitch {
	midi := midiAt(hz, a4)
	rounded := math.Round(midi)
	if !(rounded >= 0 && rounded <= 127) {
		return Pitch{}
	}
	nearest := int(rounded)
	return Pitch{Note: NoteName(nearest), Hz: hz, Cents: 100 * (midi - float64(nearest))}
}

// CentsFrom measures deviation from a fixed MIDI target at the same reference.
func CentsFrom(hz float64, a4, target int) float64 {
	return 100 * (midiAt(hz, a4) - float64(target))
}

func Detect(x *[Window]float32) Pitch {
	return Analyze(x).Pitch
}

// Analyze shares the detector's DC-removed RMS gate with the display.
func Analyze(x *[Window]float32) Reading {
	var sum, power float64
	for _, v := range x {
		f := float64(v)
		sum += f
		power += f * f
	}
	if power == 0 {
		return Reading{Level: Silent}
	}
	ac := power - sum*sum/Window
	if math.IsNaN(ac) {
		return Reading{}
	}
	if ac < Window*minRMS*minRMS {
		return Reading{Level: Weak}
	}
	// Second differences emphasize broadband noise. A 1400 Hz sine has
	// a ratio of 0.0011, white noise about 6. Leave smooth signals alone.
	var roughness float64
	for i := 2; i < len(x); i++ {
		d := float64(x[i]) - 2*float64(x[i-1]) + float64(x[i-2])
		roughness += d * d
	}
	if roughness > .01*ac {
		// Smooth only the detector input, after measuring the original level.
		// Look ahead so the first comparison samples get a full window.
		const width = 9
		var smooth [Window]float32
		var rolling float64
		for i := len(x) - 1; i >= 0; i-- {
			rolling += float64(x[i])
			if i+width < len(x) {
				rolling -= float64(x[i+width])
			}
			smooth[i] = float32(rolling / float64(min(width, len(x)-i)))
		}
		x = &smooth
	}
	pitch := detectPitch(x)
	// Decay across a long period biases the unnormalized YIN minimum.
	// Refine only the low register, leaving the cutoff fit and the
	// detector's choice of fundamental intact.
	if pitch.Hz > minHz*(1+lowEdgeWindow) && pitch.Hz <= 100 {
		period := 48000 / pitch.Hz
		if fit := refinePeriod(x, period, 1, period); inRange(fit) {
			pitch = PitchAt(48000/fit, DefaultA4)
		}
	}
	return Reading{Pitch: pitch, Candidate: lockedCandidate(x, pitch.Hz), Level: Present}
}

// YIN steps 2–5 (de Cheveigné & Kawahara, 2002). Keep the first deep
// CMNDF minimum unless a much clearer minimum near twice its period
// indicates a dominant second harmonic.
func detectPitch(x *[Window]float32) Pitch {
	var total, left, mid float64
	prev, norm := 1., 1.
	var firstPeriod, firstNorm float64
	limit := maxLag
	var group lagGroup
	for lag := 1; lag <= limit; lag++ {
		d := group.difference(x, lag)
		total += d
		if total == 0 {
			return Pitch{}
		}
		next := d * float64(lag) / total
		if norm < threshold && norm < prev && norm <= next {
			period := interpolate(lag-1, left, mid, d, 1)
			// Normalization can move the valley one sample earlier than
			// the raw minimum. Recenter only if the next sample confirms it.
			if period == 0 && d < mid && lag < maxLag {
				right := group.difference(x, lag+1)
				if d <= right {
					period = interpolate(lag, mid, d, right, 1)
				}
			}
			if math.Abs(period-minPeriod) <= minPeriod*edgeWindow {
				// 14 periods at 1400 Hz also align seven periods of a 700 Hz fundamental.
				period = refinePeriod(x, minPeriod, 14, period)
			} else if math.Abs(period-maxPeriod) <= maxPeriod*lowEdgeWindow {
				period = refinePeriod(x, maxPeriod, 1, maxPeriod)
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
				return PitchAt(48000/period, DefaultA4)
			}
		}
		left, mid = mid, d
		prev, norm = norm, next
	}
	if firstPeriod != 0 {
		return PitchAt(48000/firstPeriod, DefaultA4)
	}
	return Pitch{}
}

type lagGroup struct {
	first int
	sums  [4]float64
}

// Compute four adjacent lags together, keeping each sum in sample order.
// The valley check can look one sample ahead across a group boundary.
func (g *lagGroup) difference(x *[Window]float32, lag int) float64 {
	// Overlap the previous group if the final one would exceed maxLag.
	first := min(lag-(lag-1)%len(g.sums), maxLag-len(g.sums)+1)
	index := lag - first
	if g.first == first {
		return g.sums[index]
	}
	var a, b, c, d float64
	for i, v := range x[:comparison] {
		y := (*[4]float32)(x[i+first:])
		u := float64(v)
		da, db := u-float64(y[0]), u-float64(y[1])
		dc, dd := u-float64(y[2]), u-float64(y[3])
		a += da * da
		b += db * db
		c += dc * dc
		d += dd * dd
	}
	g.first = first
	g.sums = [4]float64{a, b, c, d}
	return g.sums[index]
}

func nearDouble(first, period float64) bool {
	target := 2 * first
	return inRange(period) && math.Abs(period-target) <= target*octaveTolerance
}

func inRange(period float64) bool {
	return period >= minPeriod && period <= maxPeriod
}

func interpolate(lag int, left, mid, right, radius float64) float64 {
	curvature := left - 2*mid + right
	if !(curvature > 0) {
		return 0
	}
	offset := (left - right) / (2 * curvature)
	if math.Abs(offset) > radius {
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

func waveformDistance(x *[Window]float32, a, b int) float64 {
	var aa, ab, bb float64
	for i := range comparison {
		u, v := float64(x[i+a]), float64(x[i+b])
		aa += u * u
		ab += u * v
		bb += v * v
	}
	if aa == 0 || bb == 0 {
		return math.NaN()
	}
	return 1 - ab/math.Sqrt(aa*bb)
}

// Compare normalized waveforms to remove amplitude decay. Center the
// multi-cycle fit on the candidate to avoid extrapolating from the cutoff.
func refinePeriod(x *[Window]float32, edge float64, cycles int, center float64) float64 {
	target := edge * float64(cycles)
	lag := int(math.Round(center * float64(cycles)))
	mid := (waveformDistance(x, 0, lag) + waveformDistance(x, 1, lag+1)) / 2
	p := interpolate(lag, waveformDistance(x, 1, lag), mid, waveformDistance(x, 0, lag+1), 1+target*edgeWindow) / float64(cycles)
	if p > 0 && math.Abs(48000/p-48000/edge) < 5e-8 {
		return edge
	}
	return p
}

// A strong harmonic also repeats after two or three cycles. Only offer
// a lower pitch if the longer period matches substantially better.
// Normalizing the two segments keeps amplitude decay out of the score.
func lockedCandidate(x *[Window]float32, hz float64) float64 {
	// Leave headroom above the highest lock (E4) for A4 adjustment
	// and the one-semitone acceptance window.
	const maxLockHz = 370
	const minImprovement = .002
	if hz < 2*minHz || hz > 3*maxLockHz {
		return 0
	}
	period := 48000 / hz
	best := math.Inf(1)
	for n := 1; n <= 3; n++ {
		center := period * float64(n)
		if center > maxPeriod*(1+octaveTolerance) {
			break
		}
		lag := int(math.Round(center))
		left, mid, right := waveformDistance(x, 0, lag-1), waveformDistance(x, 0, lag), waveformDistance(x, 0, lag+1)
		fit := interpolate(lag, left, mid, right, 1+center*octaveTolerance)
		if fit == 0 {
			return 0
		}
		depth := minimum(left, mid, right)
		if n > 1 && inRange(fit) && best-depth >= minImprovement && depth <= best*maxRatio {
			return 48000 / fit
		}
		best = min(best, depth)
		// A near-perfect shorter period cannot justify a correction.
		if best < minImprovement {
			return 0
		}
	}
	return 0
}
