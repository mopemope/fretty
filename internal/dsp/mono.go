// Package dsp processes audio blocks without device I/O.
package dsp

import (
	"math"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
)

// Mono processes one channel. Its zero value is muted bypass.
// A Mono must not be copied after first use.
type Mono struct {
	Controls
	chain                 *chain
	click                 metronome
	inputGain, outputGain gainRamp
	info                  NAMInfo
	model                 *nam.Model
	dry                   [512]float32
	dryMix                int
	dryGain               float32
	failed                bool // owned by the processing thread
}

// SetBypassGainDB trims only the dry side of the NAM crossfade.
// Configure it before starting the processing thread.
func (m *Mono) SetBypassGainDB(db float64) {
	m.dryGain = float32(math.Pow(10, db/20))
}

// ModelName returns the capture name, if supplied in the model metadata.
func (m *Mono) ModelName() string { return m.info.Name }

// Process borrows caller-owned buffers for one block on the audio thread.
// Buffers may be identical for in-place use, but must not partially overlap.
// Missing and non-finite inputs are replaced with zeros. False indicates
// a latched model fault. Discard the processor after stopping the stream.
func (m *Mono) Process(dst, src []float32) bool {
	ok, _ := m.ProcessBlock(dst, src)
	return ok
}

// ProcessBlock also returns the mute state applied to this block.
func (m *Mono) ProcessBlock(dst, src []float32) (ok, muted bool) {
	return m.ProcessGeneration(dst, src, m.Generation())
}

// ProcessGeneration shares the block’s tuner snapshot with the PRE tap.
func (m *Mono) ProcessGeneration(dst, src []float32, generation uint64) (ok, muted bool) {
	if m.failed {
		clear(dst)
		return false, true
	}
	play := m.playback.Load()
	enabled := play&audible != 0
	dry := generation%2 != 0 || m.Bypassed()
	m.applyGains(m.gains.Load(), enabled)
	clickGain := m.outputGain
	if enabled {
		for i := range dst {
			gain := m.inputGain.next()
			if m.model == nil && m.chain == nil {
				gain *= m.outputGain.next()
			}
			var x float32
			if i < len(src) {
				x = src[i] * gain
			}
			if !finite(x) {
				x = 0
			}
			dst[i] = x
		}
	} else {
		clear(dst)
	}
	if m.model != nil || m.chain != nil {
		target := 0
		if dry {
			target = fadeSamples
		}
		if !enabled {
			m.dryMix = target
		}
		if !enabled || (target == 0 && m.dryMix == 0) {
			// Muted blocks advance history with silence.
			if !m.wet(dst) {
				clear(dst)
				m.failed = true
				return false, !enabled
			}
		} else if !m.mixBypass(dst, target) {
			clear(dst)
			m.failed = true
			return false, false
		}
		for i, x := range dst {
			x *= m.outputGain.next()
			if !finite(x) {
				clear(dst)
				m.failed = true
				return false, !enabled
			}
			dst[i] = x
		}
		if !enabled {
			clear(dst)
		}
	}
	if enabled && generation%2 == 0 && play&tempoMask != 0 {
		m.click.mix(dst, play, clickGain)
	}
	return true, !enabled
}

func finite(x float32) bool { return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) }

const fadeSamples = 240 // 5 ms at 48 kHz

// Keep the model history current even when only the dry signal is audible.
// Both paths share the input gain and the final output gain.
func (m *Mono) mixBypass(samples []float32, target int) bool {
	for len(samples) > 0 {
		n := copy(m.dry[:], samples)
		block := samples[:n]
		if !m.wet(block) {
			return false
		}
		for i, wet := range block {
			if !finite(wet) {
				return false
			}
			if m.dryMix < target {
				m.dryMix++
			} else if m.dryMix > target {
				m.dryMix--
			}
			mix := float32(m.dryMix) / fadeSamples
			block[i] = wet*(1-mix) + m.dry[i]*m.dryGain*mix
		}
		samples = samples[n:]
	}
	return true
}

// Retarget the pair together. An unchanged target on one side can still
// have a ramp in flight, which must finish in sync with the other side.
func (m *Mono) applyGains(pair uint32, enabled bool) {
	in := coefficients[int(int8(pair))-MinGainDB]
	out := coefficients[int(int8(pair>>8))-MinGainDB]
	ramp := enabled && pair&smooth != 0
	if in == m.inputGain.target && out == m.outputGain.target && (ramp || m.inputGain.remaining == 0 && m.outputGain.remaining == 0) {
		return
	}
	m.inputGain.set(in, ramp)
	m.outputGain.set(out, ramp)
}

// Both ramps advance once per output frame, on opposite sides of NAM.
// Multiplication by a constant ratio gives equal dB steps. Keep the
// accumulator in float64 and snap to the original coefficient at the end.
type gainRamp struct {
	current, ratio float64
	target         float32
	remaining      int
}

func (g *gainRamp) set(target float32, ramp bool) {
	if !ramp || g.current == float64(target) {
		*g = gainRamp{current: float64(target), target: target}
		return
	}
	if g.current == 0 {
		g.current = 1
	}
	g.target = target
	g.remaining = fadeSamples
	g.ratio = math.Pow(float64(target)/g.current, 1.0/fadeSamples)
}

func (g *gainRamp) next() float32 {
	if g.remaining == 0 {
		return g.target
	}
	g.remaining--
	if g.remaining == 0 {
		g.current = float64(g.target)
	} else {
		g.current *= g.ratio
	}
	return float32(g.current)
}
