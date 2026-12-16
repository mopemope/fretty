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
// Stop at the first deep local CMNDF minimum, even outside the
// display range. No global-minimum fallback for unpitched signals.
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
	for lag := 1; lag <= maxLag; lag++ {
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
			curvature := left - 2*mid + d
			if curvature <= 0 {
				return Pitch{}
			}
			offset := (left - d) / (2 * curvature)
			hz := 48000 / (float64(lag-1) + offset)
			if math.Abs(offset) <= 1 && hz >= 65 && hz <= 1400 {
				return note(hz)
			}
			return Pitch{}
		}
		left, mid = mid, d
		prev, norm = norm, next
	}
	return Pitch{}
}
