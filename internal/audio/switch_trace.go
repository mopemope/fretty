package audio

import (
	"context"
	"sync/atomic"
	"time"
)

// Each UI request owns one trace, including a superseded preparation.
// A canceled worker may finish after the UI exits. It only publishes a
// category atomically; the callback never accesses that field.
type switchKey struct{}
type switchTrace struct {
	preflight atomic.Value
	record    switchRecord
}

func traceFrom(ctx context.Context) *switchTrace {
	t, _ := ctx.Value(switchKey{}).(*switchTrace)
	return t
}

func (t *switchTrace) decision(reason string) {
	if t != nil {
		t.preflight.Store(reason)
	}
}

// Captured at the same pending.Load as the actual audio processing.
// Looking up pending again after process would lose the final block.
type fadeObservation struct {
	trace                    *switchTrace
	pending, fading, applied bool
	abort                    string
}

type switchRecord struct {
	Requested time.Duration `json:"requested_at_ns"`
	Live      bool          `json:"live"`
	Decision  string        `json:"preflight"`
	FadeStart time.Duration `json:"fade_start_ns,omitempty"`
	Applied   time.Duration `json:"applied_at_ns,omitempty"`
	Abort     string        `json:"abort,omitempty"`
	Outcome   string        `json:"outcome"`
	Load      blockLoad     `json:"transition"`
}

const bucketWidth = 10 * time.Microsecond

type peakThread struct {
	CPU      time.Duration `json:"cpu_ns"`
	Policy   string        `json:"policy"`
	Priority int32         `json:"priority"`
}

type threadLoad struct {
	OverHalf   uint64     `json:"over_half_budget"`
	Samples    uint64     `json:"samples"`
	LowCPUOver uint64     `json:"low_cpu_over_budget"`
	Peak       peakThread `json:"at_go_max,omitzero"`
}

type blockStats struct {
	Thread    threadLoad    `json:"thread,omitzero"`
	Total     time.Duration `json:"go_total_ns"`
	MinFrames uint32        `json:"min_frames"`
	MaxFrames uint32        `json:"max_frames"`
	Count     uint64        `json:"callbacks"`
	First     time.Duration `json:"first_start_ns,omitempty"`
	End       time.Duration `json:"last_end_ns,omitempty"`
	Max       time.Duration `json:"go_max_ns"`
	P99       time.Duration `json:"go_p99_ns"`
	Over      uint64        `json:"go_over_budget"`
	GapMax    time.Duration `json:"interval_max_ns"`
	GapOver   uint64        `json:"interval_over_budget"`
}

type blockLoad struct {
	blockStats
	histogram callbackHistogram
}

// Only the variable line-mode trial needs a wider range. Keep the fixed
// storage for Library, where each saved switch owns a histogram.
type callbackHistogram struct {
	fixed [2048]uint64
	wide  []uint64
}

func (h *callbackHistogram) bins() []uint64 {
	if h.wide != nil {
		return h.wide
	}
	return h.fixed[:]
}

func (h *callbackHistogram) add(elapsed time.Duration) {
	bins := h.bins()
	bins[min((elapsed-1)/bucketWidth, time.Duration(len(bins)-1))]++
}

func (l *blockLoad) add(start, end time.Duration, frames uint32, previous time.Duration, prevFrames uint32) {
	if l.Count == 0 {
		l.First = start
		l.MinFrames = frames
	}
	l.MinFrames = min(l.MinFrames, frames)
	l.MaxFrames = max(l.MaxFrames, frames)
	l.End = end
	l.Count++
	elapsed := end - start
	l.Total += elapsed
	l.Max = max(l.Max, elapsed)
	if elapsed > budget(frames) {
		l.Over++
	}
	l.histogram.add(elapsed)
	if prevFrames != 0 {
		gap := start - previous
		l.GapMax = max(l.GapMax, gap)
		if gap > budget(prevFrames) {
			l.GapOver++
		}
	}
}

func budget(frames uint32) time.Duration {
	return time.Duration(frames) * time.Second / 48000
}

func (h *callbackHistogram) percentile99(count uint64, peak time.Duration) time.Duration {
	hist := h.bins()
	rank := count - count/100
	for i, n := range hist {
		if n >= rank {
			if i == len(hist)-1 {
				return peak
			}
			return min(peak, time.Duration(i+1)*bucketWidth)
		}
		rank -= n
	}
	return 0
}
