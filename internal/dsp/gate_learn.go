package dsp

import (
	"math"
	"slices"
	"sync/atomic"
)

const (
	GateWaitNoise = iota
	GateNoise
	GateWaitNote
	GateNote
	GateDone
)
const gateWindow = 960 // 20 ms at 48 kHz

// GateLearn belongs to one muted Rig. The audio thread publishes a window
// only once and never revisits it. No waveform is recorded.
type GateLearn struct {
	owner           *Controls
	plan            *plan
	generation      uint64
	input           int
	step            atomic.Int32
	frames          atomic.Int32
	noise, note     [100]float32
	previous, older float32
	clipped         atomic.Bool
}

func (c *Controls) LearnGate() *GateLearn {
	in, _ := c.GainTargets()
	g := &GateLearn{owner: c, plan: c.effects.Load(), generation: c.Generation(), input: in}
	c.learn.Store(g)
	return g
}

func (g *GateLearn) Cancel() { g.owner.learn.CompareAndSwap(g, nil) }

func (g *GateLearn) Valid(c *Controls) bool {
	return c == g.owner && c.learn.Load() == g && g.plan != nil && c.effects.Load() == g.plan && c.Muted() && !c.Bypassed() && g.generation%2 == 0 && g.generation == c.Generation()
}

func (g *GateLearn) Progress() (step, percent int) {
	step = int(g.step.Load())
	return step, int(g.frames.Load()) / gateWindow
}

func (g *GateLearn) Start() {
	step := g.step.Load()
	if step == GateWaitNoise || step == GateWaitNote {
		g.frames.Store(0)
		g.step.Store(step + 1)
	}
}

func (g *GateLearn) feed(src []float32) {
	step := g.step.Load()
	if step != GateNoise && step != GateNote {
		return
	}
	peaks := &g.noise
	if step == GateNote {
		peaks = &g.note
	}
	n := int(g.frames.Load())
	gain := coefficients[g.input-MinGainDB]
	for _, x := range src[:min(len(src), len(peaks)*gateWindow-n)] {
		level := float32(math.Abs(float64(x)))
		if !(level < 1 && level*gain < 1) {
			g.clipped.Store(true)
			g.step.Store(GateDone)
			return
		}
		level *= gain
		if step == GateNote {
			// Invert gateState.confirm: the stronger sample must clear open,
			// the weaker one close, allowing one intervening zero crossing.
			recent := max(g.previous, g.older)
			g.older, g.previous = g.previous, level
			level = min(max(level, recent), min(level, recent)*gateCloseRatio)
		}
		peaks[n/gateWindow] = max(peaks[n/gateWindow], level)
		n++
	}
	g.frames.Store(int32(n))
	if n == len(peaks)*gateWindow {
		g.previous, g.older = 0, 0
		g.step.Store(step + 1)
	}
}

// Proposal runs on the control side. Allow 1 dB above peak noise even
// at close, and 3 dB below the soft note's lower decile at open.
func (g *GateLearn) Proposal(c *Controls) (low, high int, reason string) {
	if !g.Valid(c) {
		return 0, 0, "Input changed"
	}
	if g.step.Load() != GateDone {
		return 0, 0, "Incomplete measurement"
	}
	if g.clipped.Load() {
		return 0, 0, "Input clipped or invalid"
	}
	noise, note := g.noise, g.note
	slices.Sort(noise[:])
	slices.Sort(note[:])
	peak := noise[len(noise)-1]
	if peak == 0 || peak > 4*noise[50] {
		return 0, 0, "Silent or unstable input"
	}
	if note[10] == 0 {
		return 0, 0, "Sustain soft notes longer"
	}
	low = max(-100, int(math.Ceil(20*math.Log10(float64(peak))))+gateHysteresis+1)
	high = min(0, int(math.Floor(20*math.Log10(float64(note[10]))))-3)
	if high < low {
		return 0, 0, "Noise and soft notes overlap"
	}
	return low, high, ""
}
