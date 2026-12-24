package toneplan

import (
	"math"

	"github.com/mopemope/fretty/internal/riff"
)

// Section levels combine channel energies without cancelling opposite phases.
type Section struct {
	Name     string     `json:"name"`
	RMS      float64    `json:"rms"`
	First    float64    `json:"first_50ms_rms"`
	Last     float64    `json:"last_50ms_rms"`
	Mean     [2]float64 `json:"mean_lr"`
	AC       float64    `json:"ac_rms"`
	Bands    [3]float64 `json:"band_rms"`
	Relative *ToneDelta `json:"vs_reference,omitempty"`
}

func (s Section) bandPower() [3]float64 {
	b := s.Bands
	for i := range b {
		b[i] *= b[i]
	}
	return b
}

type sectionStats struct {
	n                        int
	mean                     [2]float64
	first, last, squares, ac float64
	bands                    [3]float64
}

type bandState struct{ low, mid float64 }

var lowStep = 1 - math.Exp(-2*math.Pi*250/riff.Rate)
var midStep = 1 - math.Exp(-2*math.Pi*3000/riff.Rate)

func (f *bandState) split(x float64) (low, mid, high float64) {
	f.low += lowStep * (x - f.low)
	f.mid += midStep * (x - f.mid)
	return f.low, f.mid - f.low, x - f.mid
}

const edgeFrames = riff.Rate / 20

func (s *sectionStats) add(l, r float32, length int, state *[2]bandState) {
	s.n++
	for ch, v := range [2]float32{l, r} {
		x := float64(v)
		s.squares += x * x
		if s.n <= edgeFrames {
			s.first += x * x
		}
		if s.n > length-edgeFrames {
			s.last += x * x
		}
		// Stable variance even when the tail is almost pure DC.
		d := x - s.mean[ch]
		s.mean[ch] += d / float64(s.n)
		s.ac += d * (x - s.mean[ch])
		// Complementary one-pole bands, with history across sections.
		low, mid, high := state[ch].split(x)
		for i, y := range [3]float64{low, mid, high} {
			s.bands[i] += y * y
		}
	}
}

func (s sectionStats) result(name string) Section {
	rms := func(sum float64, n int) float64 { return math.Sqrt(max(0, sum) / float64(2*n)) }
	out := Section{Name: name, Mean: s.mean, RMS: rms(s.squares, s.n), First: rms(s.first, edgeFrames), Last: rms(s.last, edgeFrames), AC: rms(s.ac, s.n)}
	for i, y := range s.bands {
		out.Bands[i] = rms(y, s.n)
	}
	return out
}
