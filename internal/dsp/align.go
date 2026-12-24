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
func (c *chain) addProbeStage(s stage, src *namSource, size string, bypass bool) error {
	if bypass {
		s.ir, s.model = nil, nil
	} else if s.ir != nil {
		s.ir = newFIR(s.ir.taps)
	} else {
		m, err := src.build(size)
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
	leftEnergy, rightEnergy := energy(left), energy(right)
	norm := math.Sqrt(leftEnergy * rightEnergy)
	if norm == 0 {
		return 0
	}

	// Once either input has spent 60% of its energy, Cauchy-Schwarz
	// bounds the remaining normalized dot by sqrt(.4), rounded up to .65.
	// A score below minPeak-minGap can neither win nor veto a winner.
	// Zeroing it also preserves any valley between two relevant peaks.
	const minPeak, minGap = .85, .1
	minPartial := (minPeak - minGap - .65) * norm
	cut := func(x []float32, total float64) int {
		var sum float64
		for i, v := range x {
			sum += float64(v) * float64(v)
			if sum >= .6*total {
				return i + 1
			}
		}
		return len(x)
	}
	leftCut, rightCut := cut(left, leftEnergy), cut(right, rightEnergy)
	scores := make([]float64, 2*MaxLaneDelay+1)
	peak := 0
	for i := range scores {
		d := i - MaxLaneDelay
		a, b := max(0, -d), max(0, d)
		l, r := left[a:], right[b:]
		// Samples skipped by the lag already count toward the energy cut.
		stop := max(0, min(leftCut-a, rightCut-b))
		var dot float64
		for j := range stop {
			dot += float64(l[j]) * float64(r[j])
		}
		if math.Abs(dot) < minPartial {
			continue
		}
		for j := stop; j < min(len(l), len(r)); j++ {
			dot += float64(l[j]) * float64(r[j])
		}
		scores[i] = math.Abs(dot) / norm
		if scores[i] > scores[peak] {
			peak = i
		}
	}
	// The runner-up is the highest separate peak. Lags on the main lobe's
	// monotonic slopes only show how band-limited the signal is.
	lo, hi := peak, peak
	for lo > 0 && scores[lo-1] <= scores[lo] {
		lo--
	}
	for hi < len(scores)-1 && scores[hi+1] <= scores[hi] {
		hi++
	}
	best, second := scores[peak], 0.
	for i, score := range scores {
		if i < lo || i > hi {
			second = max(second, score)
		}
	}
	if best < minPeak || best-second < minGap {
		return 0
	}
	return peak - MaxLaneDelay
}
