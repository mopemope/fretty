package dsp

import "math"

// Drive is a mono soft clipper ahead of the delay and Rig stages.
type Drive struct {
	Enabled bool `json:"enabled"`
	GainDB  int  `json:"gain_db"`
	ToneHz  int  `json:"tone_hz"`
	LevelDB int  `json:"level_db"`
	Mix     int  `json:"mix_percent"`
}

type driveParams struct{ gain, pole, level, mix float64 }

func (d Drive) compile() driveParams {
	return driveParams{linear(float64(d.GainDB)), math.Exp(-2 * math.Pi * float64(d.ToneHz) / 48000), linear(float64(d.LevelDB)), float64(d.Mix) / 100}
}

func saturate(v float64) float64 { return v / math.Sqrt(1+v*v) }

// Transfer is the steady-state graph, after the tone filter has settled.
func (d Drive) Transfer(x float64) float64 {
	p := d.compile()
	return x + p.mix*(p.level*saturate(x*p.gain)-x)
}

type driveVoice struct {
	params   driveParams
	filtered float64
}

func (v *driveVoice) sample(x float64) float64 {
	p := v.params
	if p.mix == 0 {
		return x
	}
	wet := saturate(x*p.gain) * p.level
	v.filtered = wet + p.pole*(v.filtered-wet)
	if math.Abs(v.filtered) < 1e-20 {
		v.filtered = 0
	}
	return (1-p.mix)*x + p.mix*v.filtered
}

type driveState struct {
	current, next driveVoice
	remaining     int
}

// Crossfade complete outputs. Interpolating the gain and trim coefficients
// independently can create a loud burst between two level-matched sounds.
func (s *driveState) process(x []float32, p driveParams, enabled, live bool) {
	if !enabled || p.mix == 0 {
		p = driveParams{}
	}
	if !live {
		*s = driveState{current: driveVoice{params: p}}
	} else if s.remaining > 0 && p == s.current.params {
		// Reverse in place from the current blend, including an early OFF.
		s.current, s.next = s.next, s.current
		s.remaining = fadeSamples - s.remaining
	}
	for i, v := range x {
		if s.remaining == 0 {
			if s.current.params != p {
				s.next = driveVoice{params: p}
				s.remaining = fadeSamples
			} else {
				if p.mix == 0 {
					return
				}
				x[i] = float32(s.current.sample(float64(v)))
				continue
			}
		}
		a, b := s.current.sample(float64(v)), s.next.sample(float64(v))
		s.remaining--
		x[i] = float32(b + (a-b)*float64(s.remaining)/fadeSamples)
		if s.remaining == 0 {
			s.current = s.next
		}
	}
}
