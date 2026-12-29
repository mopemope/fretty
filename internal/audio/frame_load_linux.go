//go:build cgo

package audio

import (
	"time"

	logdata "github.com/mopemope/fretty/internal/diagnostics"
)

// Only line diagnostics allocate this table. Index by the exact outer
// callback size and output gate. No maps or sorting on the audio thread.
type frameHistogram struct {
	count, over uint64
	peak        time.Duration
	bins        [122]uint64
}

func (h *frameHistogram) add(elapsed, period time.Duration) {
	h.count++
	h.peak = max(h.peak, elapsed)
	if elapsed > period {
		h.over++
	}
	// Upper edges at 0%, 1% through 100%, then 105% through 200%.
	// Check overflow before multiplying even for a stalled callback.
	i := time.Duration(len(h.bins) - 1)
	if elapsed <= 2*period {
		i = (elapsed*100 + period - 1) / period
		if i > 100 {
			i = 100 + (i-100+4)/5
		}
	}
	h.bins[i]++
}

func (h *frameHistogram) p99(period time.Duration) time.Duration {
	rank := h.count - h.count/100
	for i, n := range h.bins {
		if n < rank {
			rank -= n
			continue
		}
		if i == len(h.bins)-1 {
			return h.peak
		}
		if i > 100 {
			i = 100 + (i-100)*5
		}
		return min(h.peak, time.Duration(i)*period/100)
	}
	return 0
}

func (d *diagnostics) frameSummary() []logdata.FrameLoad {
	var rows []logdata.FrameLoad
	for i := range d.byFrames {
		for gate := range d.byFrames[i] {
			h := &d.byFrames[i][gate]
			if h.count == 0 {
				continue
			}
			n := uint32(i + 1)
			rows = append(rows, logdata.FrameLoad{Frames: n, Muted: gate == 0, Count: h.count, Over: h.over, Peak: h.peak, P99: h.p99(budget(n))})
		}
	}
	return rows
}
