// Package dsp processes audio blocks without device I/O.
package dsp

import (
	"math"
	"sync/atomic"
)

// Mono passes through one channel. Its zero value is muted.
// A Mono must not be copied after first use.
type Mono struct {
	enabled atomic.Bool
}

// SetMuted may run concurrently with Process. Each block uses one setting.
func (m *Mono) SetMuted(muted bool) {
	m.enabled.Store(!muted)
}

// Process borrows caller-owned buffers for one block on the audio thread.
// Buffers may be identical for in-place use, but must not partially overlap.
// Missing input and non-finite samples produce silence. Excess input is ignored.
func (m *Mono) Process(dst, src []float32) {
	if !m.enabled.Load() {
		clear(dst)
		return
	}
	n := min(len(dst), len(src))
	for i, x := range src[:n] {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			x = 0
		}
		dst[i] = x
	}
	clear(dst[n:])
}
