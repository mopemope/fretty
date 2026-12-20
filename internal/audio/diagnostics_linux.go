//go:build cgo

package audio

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync/atomic"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
)

type event struct {
	At   time.Duration `json:"at_ns"`
	Kind string        `json:"kind"`
}

type namOversampling struct {
	Auto      bool    `json:"auto,omitempty"`
	Requested uint32  `json:"requested"`
	Applied   *uint32 `json:"applied"`
	Reason    string  `json:"fallback_reason"`
}

func (n *namOversampling) prepared(cfg config.Config, factor int, result admission) {
	if !hasNAM(cfg.Preset) {
		n.Reason = "no_nam"
		return
	}
	applied := uint32(factor)
	if applied < n.Requested {
		n.Reason = "unassessed"
		if result == overBudget || (n.Auto && applied == 2) {
			n.Reason = "over_budget"
		}
	}
	n.Applied = &applied
}

type diagnosticReport struct {
	Thread threadLoad       `json:"thread,omitzero"`
	NAM    *namOversampling `json:"nam_oversampling,omitempty"`

	Version       int           `json:"version"`
	Started       time.Time     `json:"started_at"`
	UI            string        `json:"ui"`
	Mode          string        `json:"mode"`
	Requested     int           `json:"requested_frames"`
	InputPeriod   *uint32       `json:"input_period_frames"`
	OutputPeriod  *uint32       `json:"output_period_frames"`
	Count         uint64        `json:"callbacks"`
	Min           uint32        `json:"min_frames"`
	Max           uint32        `json:"max_frames"`
	GoMax         time.Duration `json:"go_max_ns"`
	GoMaxAt       time.Duration `json:"go_max_at_ns"`
	GoP99         time.Duration `json:"go_p99_ns"`
	GoOver        uint64        `json:"go_over_budget"`
	IntervalMax   time.Duration `json:"interval_max_ns"`
	IntervalMaxAt time.Duration `json:"interval_max_at_ns"`
	IntervalOver  uint64        `json:"interval_over_budget"`
	Mute          []event       `json:"mute_changes"`
	MuteDropped   uint64        `json:"mute_changes_dropped"`
	End           time.Duration `json:"last_block_end_ns"`
	Events        []event       `json:"events"`
	Dropped       uint64        `json:"events_dropped"`
	FirstError    *event        `json:"first_audio_error"`
}

// Only Data mutates the samples. Stop can arrive independently. The control
// thread reads the samples only after device teardown.
type diagnostics struct {
	live *streamReport
	diagnosticReport
	now            func() time.Duration
	cpu            func() time.Duration
	histogram      [2048]uint64
	previous       time.Duration
	previousFrames uint32
	muted          bool
	fault          event
	published      atomic.Uint64
	stopAt         atomic.Int64 // elapsed ns + 1, zero means no unexpected stop
}

func newDiagnostics(cfg config.Config, interactive bool) *diagnostics {
	start := time.Now()
	d := &diagnostics{diagnosticReport: diagnosticReport{
		Version: 1, Started: start, UI: "line", Mode: "bypass", Requested: cfg.Audio.BlockFrames,
		Mute: make([]event, 0, 256), Events: make([]event, 0, 1024),
	}, cpu: threadCPU, now: func() time.Duration { return time.Since(start) }}
	if interactive {
		d.UI = "tui"
	}
	if cfg.Rig != nil {
		d.Mode = "rig"
	} else if cfg.ModelFile != "" {
		d.Mode = "nam"
	}
	if d.Mode != "bypass" {
		d.Version = 3
		d.NAM = &namOversampling{Requested: 1, Reason: "none"}
		switch cfg.Oversample {
		case "4", "auto":
			d.NAM.Requested = 4
			d.NAM.Auto = cfg.Oversample == "auto"
		case "2":
			d.NAM.Requested = 2
		}
	}
	return d
}

func periodValue(n uint32) *uint32 {
	if n == 0 {
		return nil
	}
	return &n
}

func (d *diagnostics) wrap(r *route) malgo.DataProc {
	return func(out, in []byte, frames uint32) {
		capture := r.beginRecording(frames)
		start := d.now()
		cpuStart := d.cpu()
		var obs fadeObservation
		ok, muted := r.processBlock(out, in, frames, &obs, capture)
		cpuEnd := d.cpu()
		end := d.now()
		if ok && frames != 0 {
			if d.live != nil {
				d.recordLibrary(obs, start, end, frames, cpuStart, cpuEnd)
			} else {
				d.Thread.observe(cpuStart, cpuEnd, end-start, d.GoMax, budget(frames))
				d.record(start, end, frames, muted)
			}
		} else {
			d.previousFrames = 0
			if d.live != nil && obs.trace != nil && obs.abort != "" {
				obs.trace.record.Abort = obs.abort
			}
			if d.fault.Kind == "" {
				switch r.fault.Load() {
				case faultBuffer:
					d.fail("buffer", end)
				case faultInference:
					d.fail("inference", end)
				default:
					if frames == 0 {
						d.note(start, "zero_frames")
					}
				}
			}
		}
		d.published.Store(d.Count)
	}
}

func (d *diagnostics) note(at time.Duration, kind string) {
	if len(d.Events) == cap(d.Events) {
		d.Dropped++
		return
	}
	d.Events = append(d.Events, event{at, kind})
}

func (d *diagnostics) record(start, end time.Duration, n uint32, muted bool) {
	if d.previousFrames != 0 {
		gap := start - d.previous
		if gap > d.IntervalMax {
			d.IntervalMax, d.IntervalMaxAt = gap, start
		}
		if gap > budget(d.previousFrames) {
			d.IntervalOver++
			d.note(start, "interval_over_budget")
		}
	}
	d.previous, d.previousFrames = start, n
	if d.Count == 0 || muted != d.muted {
		d.muted = muted
		if len(d.Mute) == cap(d.Mute) {
			d.MuteDropped++
		} else {
			kind := "unmute"
			if muted {
				kind = "mute"
			}
			d.Mute = append(d.Mute, event{start, kind})
		}
	}
	if d.Count == 0 || n < d.Min {
		d.Min = n
	}
	d.Max = max(d.Max, n)
	d.Count++
	d.End = end
	elapsed := end - start
	if elapsed > d.GoMax {
		d.GoMax, d.GoMaxAt = elapsed, end
	}
	d.histogram[min((elapsed-1)/bucketWidth, time.Duration(len(d.histogram)-1))]++
	if elapsed > budget(n) {
		d.GoOver++
		d.note(end, "go_over_budget")
	}
}

// Store only known categories, never backend messages or user paths.
func (d *diagnostics) fail(kind string, at time.Duration) {
	if d.fault.Kind == "" || at < d.fault.At {
		d.fault = event{at, kind}
	}
}

func (d *diagnostics) afterStop() {
	// Pair with the last Go callback across the native thread join.
	d.published.Load()
	if at := d.stopAt.Load(); at != 0 {
		d.fail("stopped", time.Duration(at-1))
	}
}

func (d *diagnostics) summary() diagnosticReport {
	report := d.diagnosticReport
	if d.fault.Kind != "" {
		report.FirstError = &d.fault
	}
	report.GoP99 = percentile99(&d.histogram, d.Count, d.GoMax)
	return report
}

// Transfer only the finished report and file to the writer. Even Close can
// block on a stalled filesystem.
func (d *diagnostics) finish(f io.WriteCloser, limit time.Duration) error {
	return writeDiagnostics(f, limit, d.summary())
}

func writeDiagnostics(f io.WriteCloser, limit time.Duration, report any) error {
	done := make(chan error, 1)
	go func() {
		err := json.NewEncoder(f).Encode(report)
		done <- errors.Join(err, f.Close())
	}()
	timer := time.NewTimer(limit)
	defer timer.Stop()
	select {
	case err := <-done:
		if err != nil {
			return fmt.Errorf("diagnostics: %w", err)
		}
		return nil
	case <-timer.C:
		return errors.New("diagnostics: write timed out")
	}
}
