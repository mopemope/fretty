package dsp

import (
	"math"
	"math/rand/v2"
)

// Alignment reports only the delays added by auto alignment, in samples.
func (m *Mono) Alignment() (int, int) {
	if m.chain == nil || m.chain.mixer == nil {
		return 0, 0
	}
	lag := m.chain.mixer.lag
	return max(0, lag), max(0, -lag)
}

// ShouldAlign reports whether the mixer requests a probe during Rig preparation.
func (m Mixer) ShouldAlign() bool {
	return m.AutoAlign && m.Left.DelaySamples == 0 && m.Right.DelaySamples == 0 && m.Left.Solo == m.Right.Solo
}

// Build independent branch processors from the same bytes as the live Rig.
// No shared pre, gate, mixer, post or master processing enters the measurement.
func (c *chain) addProbeStage(s stage, data []byte, size string, bypass bool) error {
	if bypass {
		s.ir, s.model = nil, nil
	} else if s.ir != nil {
		s.ir = newFIR(s.ir.taps)
	} else {
		m, err := NewSizedNAM(data, size)
		if err != nil {
			return err
		}
		s.model = m.model
	}
	c.stages = append(c.stages, s)
	return nil
}

func (c *chain) measureLag(p *plan, split int) int {
	// Avoid interpreting an incomplete sequence of long IR tails as a peak.
	var tails [2]int
	for _, s := range c.stages {
		if s.ir != nil {
			side := 0
			if s.right {
				side = 1
			}
			tails[side] += len(s.ir.taps) - 1
			if tails[side] > MaxLaneDelay {
				return 0
			}
		}
	}
	var q plan
	copy(q.Blocks[:], p.Blocks[split:])
	copy(q.params[:], p.params[split:])
	const burst = 1024
	left, right := make([]float32, 6144), make([]float32, 6144)
	rng := rand.New(rand.NewPCG(6, 42))
	for i := range burst {
		left[i] = (rng.Float32() - .5) * .25
	}
	for i := 0; i < len(left); i += 512 {
		if !c.process(left[i:i+512], right[i:i+512], &q) {
			return 0
		}
	}
	return estimateLag(left, right)
}

// Full-energy normalization penalizes partial matches. Absolute correlation
// accepts polarity reversal, without changing either branch's polarity.
func estimateLag(left, right []float32) int {
	energy := func(x []float32) float64 {
		var total, tail float64
		for i, v := range x {
			e := float64(v) * float64(v)
			total += e
			if i >= len(x)-256 {
				tail += e
			}
		}
		if total < 1e-8 || tail > .01*total {
			return 0
		}
		return total
	}
	norm := math.Sqrt(energy(left) * energy(right))
	if norm == 0 {
		return 0
	}
	best, second := 0., 0.
	lag := 0
	for d := -MaxLaneDelay; d <= MaxLaneDelay; d++ {
		l, r := left[max(0, -d):], right[max(0, d):]
		var dot float64
		for i := range min(len(l), len(r)) {
			dot += float64(l[i]) * float64(r[i])
		}
		score := math.Abs(dot) / norm
		if score > best {
			best, second, lag = score, best, d
		} else {
			second = max(second, score)
		}
	}
	if best < .85 || best-second < .1 {
		return 0
	}
	return lag
}
