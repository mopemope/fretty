//go:build cgo

package audio

import (
	"time"

	logdata "github.com/mopemope/fretty/internal/diagnostics"
)

// Keep only the finished counters across restarts, not the four histograms.
type stateReport struct {
	Muted         blockStats `json:"steady_muted"`
	Unmuted       blockStats `json:"steady_unmuted"`
	SwitchMuted   blockStats `json:"transition_muted"`
	SwitchUnmuted blockStats `json:"transition_unmuted"`
}

func (d *diagnostics) stateSummary() stateReport {
	for i := range d.byState {
		d.byState[i].finish()
	}
	return stateReport{d.byState[0].blockStats, d.byState[1].blockStats, d.byState[2].blockStats, d.byState[3].blockStats}
}

// Use the actual output gate and pending snapshot from this callback, including
// the final block of a fade and requests past the switch detail limit.
func (d *diagnostics) recordState(start, end time.Duration, frames uint32, muted, switching bool, sample *threadSample) {
	i := 0
	if !muted {
		i++
	}
	if d.byFrames != nil {
		d.byFrames[frames-1][i].add(sample.elapsed, sample.period)
	}
	if switching {
		i += 2
	}
	l := &d.byState[i]
	l.Thread.observe(sample, l.Max)
	l.add(start, end, frames, d.previous, d.previousFrames)

	// Preserve processing overruns and starts at least a whole period late.
	// Ordinary start jitter is still counted but cannot evict this history.
	if sample.elapsed <= sample.period && (d.previousFrames == 0 || start-d.previous < 2*budget(d.previousFrames)) {
		return
	}
	e := logdata.Incident{At: start, Stream: d.streamNumber, Frames: frames, Muted: muted,
		Transition: switching, Go: sample.elapsed, CPU: sample.peak.CPU, Previous: d.previousFrames}
	if d.previousFrames != 0 {
		e.Interval, e.Between = start-d.previous, start-d.previousEnd
	}
	d.Timeline.Record(e)
}

// Only the control loop calls mark. It never reads callback-owned fields.
func (d *diagnostics) mark() {
	d.Timeline.Mark(logdata.Marker{At: d.now(), Stream: d.streamNumber})
}
