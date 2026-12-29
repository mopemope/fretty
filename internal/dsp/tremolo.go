package dsp

import "math"

// Tremolo applies one envelope to both channels after POST Delay.
type Tremolo struct {
	Enabled bool    `json:"enabled"`
	Rate    float64 `json:"rate_hz"`
	Depth   int     `json:"depth_percent"`
	Shape   int     `json:"shape_percent"`
}

type tremoloState struct {
	phase              float64
	step, depth, shape fxRamp
}

// Two smoothstep passes flatten the peaks without a hard discontinuity.
func tremoloGain(phase, depth, shape float64) float64 {
	x := math.Cos(phase)
	y := x * (1.5 - .5*x*x)
	y *= 1.5 - .5*y*y
	return 1 - depth*.5*(1-x-shape*(y-x))
}

// Envelope gives the editor the steady gain at a position in cycles.
func (d Tremolo) Envelope(cycles float64) float64 {
	return tremoloGain(2*math.Pi*cycles, float64(d.Depth)/100, float64(d.Shape)/100)
}

func (s *tremoloState) process(left, right []float32, d Tremolo, live bool, levels *Peaks) {
	if d.Enabled {
		levels.Input = blockPeak(blockPeak(levels.Input, left), right)
		moving := s.step.value != 0
		s.step.set(2*math.Pi*d.Rate/48000, moving)
		s.shape.set(float64(d.Shape)/100, moving)
		s.depth.set(float64(d.Depth)/100, live)
	} else {
		if s.step.value == 0 {
			return
		}
		s.depth.set(0, live)
	}
	for i := range left {
		g := float32(tremoloGain(s.phase, s.depth.next(), s.shape.next()))
		left[i] *= g
		if right != nil {
			right[i] *= g
		}
		s.phase += s.step.next()
		if s.phase >= 2*math.Pi {
			s.phase -= 2 * math.Pi
		}
		if !d.Enabled && s.depth.left == 0 {
			*s = tremoloState{}
			return
		}
	}
	if d.Enabled {
		levels.Output = blockPeak(blockPeak(levels.Output, left), right)
	}
}
