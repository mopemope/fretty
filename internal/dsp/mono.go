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
	info    NAMInfo
	model   *nam.Model
	dry     [512]float32
	dryMix  int
	dryGain float32
	failed  bool // owned by the processing thread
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
	enabled := m.enabled.Load()
	inGain, outGain := float32(1), float32(1)
	if g := m.gains.Load(); g != nil {
		inGain, outGain = g.input, g.output
	}
	if m.model == nil {
		inGain *= outGain
	}
	if enabled {
		n := min(len(dst), len(src))
		for i, x := range src[:n] {
			x *= inGain
			if !finite(x) {
				x = 0
			}
			dst[i] = x
		}
		clear(dst[n:])
	} else {
		clear(dst)
	}
	if m.model != nil {
		target := 0
		if generation%2 != 0 || m.Bypassed() {
			target = fadeSamples
		}
		if !enabled {
			m.dryMix = target
		}
		if !enabled || (target == 0 && m.dryMix == 0) {
			// Muted blocks advance history with silence.
			m.model.Process(dst, dst)
		} else if !m.mixBypass(dst, target) {
			clear(dst)
			m.failed = true
			return false, false
		}
		for i, x := range dst {
			x *= outGain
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
		m.model.Process(block, block)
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
