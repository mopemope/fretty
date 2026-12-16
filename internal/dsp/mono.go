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
	info   NAMInfo
	model  *nam.Model
	failed bool // owned by the processing thread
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
		// Advance history with silence during mute, never with the muted guitar.
		m.model.Process(dst, dst)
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
