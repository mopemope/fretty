//go:build cgo

package audio

import (
	"context"
	"time"

	"github.com/mopemope/fretty/internal/config"
	logdata "github.com/mopemope/fretty/internal/diagnostics"
)

// All timestamps use one monotonic origin across device restarts.
// No model, preset or device identifiers are retained.
type libraryReport struct {
	Timeline        *logdata.Timeline `json:"timeline"`
	Version         int               `json:"version"`
	Mode            string            `json:"mode"`
	Started         time.Time         `json:"started_at"`
	Requested       int               `json:"requested_frames"`
	Streams         []*streamReport   `json:"streams"`
	Dropped         uint64            `json:"streams_dropped"`
	SwitchesDropped uint64            `json:"switches_dropped"`
	SetupError      string            `json:"setup_error,omitempty"`
	Quality         string            `json:"quality,omitempty"`
	Oversample      bool              `json:"requested_2x"`
	remaining       int
	awaitingRestart *streamReport
}

type streamReport struct {
	CaptureBytes  *logdata.BufferAttributes `json:"capture_bytes,omitempty"`
	PlaybackBytes *logdata.BufferAttributes `json:"playback_bytes,omitempty"`
	States        stateReport               `json:"states"`
	Factor        int                       `json:"nam_factor,omitempty"`
	Delay         int                       `json:"nam_delay_samples"`
	Closing       time.Duration             `json:"closing_at_ns,omitempty"`
	Open          time.Duration             `json:"open_at_ns"`
	Started       time.Duration             `json:"started_at_ns,omitempty"`
	Closed        time.Duration             `json:"closed_at_ns"`
	Input         *uint32                   `json:"input_period_frames"`
	Output        *uint32                   `json:"output_period_frames"`
	Fault         *event                    `json:"first_audio_error"`
	Regular       blockLoad                 `json:"non_transition"`
	Switches      []*switchRecord           `json:"switches"`
	RestartNS     time.Duration             `json:"restart_ns,omitempty"`
	Restart       bool                      `json:"restart_requested"`
	traces        []*switchTrace
	last          *switchTrace
}

func newLibraryReport(cfg config.Config) *libraryReport {
	quality := cfg.Oversample
	if quality == "2" {
		quality = ""
	}
	return &libraryReport{Version: 6, Timeline: logdata.NewTimeline(), Mode: "library", Quality: quality, Oversample: cfg.Oversample == "2", Started: time.Now(), Requested: cfg.Audio.BlockFrames,
		Streams: make([]*streamReport, 0, 64), remaining: 128}
}

func (l *libraryReport) stream(cfg config.Config) *diagnostics {
	d := newStreamDiagnostics(cfg, true, l.Timeline, uint64(len(l.Streams))+l.Dropped+1)
	d.now = func() time.Duration { return time.Since(l.Started) }
	s := &streamReport{Switches: []*switchRecord{}}
	d.live = s
	if len(l.Streams) < cap(l.Streams) {
		l.Streams = append(l.Streams, s)
	} else {
		l.Dropped++
	}
	return d
}

func (l *libraryReport) request(d *diagnostics) func(context.Context, bool) context.Context {
	return func(ctx context.Context, live bool) context.Context {
		s := d.live
		s.last = nil
		if l.remaining == 0 || l.Dropped != 0 {
			l.SwitchesDropped++
			return ctx
		}
		l.remaining--
		t := &switchTrace{}
		t.record.Requested = d.now()
		t.record.Live = live
		s.last = t
		s.traces = append(s.traces, t)
		return context.WithValue(ctx, switchKey{}, t)
	}
}

// Data owns the counters until stream.close joins it. An untracked fade
// after the detail cap must not contaminate the steady-path sample.
func (d *diagnostics) recordLibrary(obs fadeObservation, start, end time.Duration, n uint32, sample *threadSample) {
	s := d.live
	if !obs.pending {
		s.Regular.Thread.observe(sample, s.Regular.Max)
		s.Regular.add(start, end, n, d.previous, d.previousFrames)
	} else if obs.trace != nil {
		r := &obs.trace.record
		r.Load.Thread.observe(sample, r.Load.Max)
		r.Load.add(start, end, n, d.previous, d.previousFrames)
		if obs.fading && r.FadeStart == 0 {
			r.FadeStart = start
		}
		if obs.applied {
			r.Applied = end
		}
		if obs.abort != "" {
			r.Abort = obs.abort
		}
	}
}

func (l *blockLoad) finish() {
	l.P99 = percentile99(&l.histogram, l.Count, l.Max)
}

func (l *libraryReport) finishStream(d *diagnostics, restart bool) {
	s := d.live
	// The next stream can start successfully even if it exceeds the log cap.
	// Consume the pending restart once, including on a failed open.
	if prev := l.awaitingRestart; prev != nil && s.Started != 0 {
		prev.RestartNS = s.Started - prev.Closing
	}
	l.awaitingRestart = nil
	if restart && s.Closing != 0 && l.Dropped == 0 {
		l.awaitingRestart = s
	}
	s.Closed = max(d.closedAt, d.fault.At)
	if d.closedAt == 0 {
		// Startup can fail before there is a device to tear down.
		s.Closed = d.now()
	}
	l.Timeline.End = s.Closed
	s.Input, s.Output = d.InputPeriod, d.OutputPeriod
	s.CaptureBytes, s.PlaybackBytes = d.CaptureBytes, d.PlaybackBytes
	if d.fault.Kind != "" {
		s.Fault = &d.fault
	}
	s.Restart = restart
	s.Regular.finish()
	s.States = d.stateSummary()
	for _, t := range s.traces {
		r := &t.record
		r.Load.finish()
		r.Decision = "not_evaluated"
		if v := t.preflight.Load(); v != nil {
			r.Decision = v.(string)
		}
		switch {
		case r.Applied != 0:
			r.Outcome = "gapless"
		case restart && t == s.last && r.Live:
			r.Outcome = "fallback"
			if r.Decision == "admitted" && r.Load.Count == 0 && r.Abort == "" {
				r.Abort = "not_started"
			}
		case restart && t == s.last:
			r.Outcome = "stopped"
		default:
			r.Outcome = "incomplete"
		}
		s.Switches = append(s.Switches, r)
	}
}
