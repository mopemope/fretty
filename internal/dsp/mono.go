// Package dsp processes audio blocks without device I/O.
package dsp

import (
	"math"
	"sync/atomic"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
)

// Mono processes one channel. Its zero value is muted bypass.
// A Mono must not be copied after first use.
type Mono struct {
	enabled atomic.Bool
	model   *nam.Model
	failed  bool // owned by the processing thread
}

// SetMuted may run concurrently with Process. Each block uses one setting.
func (m *Mono) SetMuted(muted bool) {
	m.enabled.Store(!muted)
}

// Process borrows caller-owned buffers for one block on the audio thread.
// Buffers may be identical for in-place use, but must not partially overlap.
// Missing and non-finite inputs are replaced with zeros. False indicates
// a latched model fault. Discard the processor after stopping the stream.
func (m *Mono) Process(dst, src []float32) bool {
	if m.failed {
		clear(dst)
		return false
	}
	enabled := m.enabled.Load()
	if enabled {
		n := min(len(dst), len(src))
		for i, x := range src[:n] {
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
		for _, x := range dst {
			if !finite(x) {
				clear(dst)
				m.failed = true
				return false
			}
		}
		if !enabled {
			clear(dst)
		}
	}
	return true
}

func finite(x float32) bool { return !math.IsNaN(float64(x)) && !math.IsInf(float64(x), 0) }
