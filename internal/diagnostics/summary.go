package diagnostics

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"time"
	"unicode/utf8"
)

// The audio writer is Linux+cgo only. Keep the reader usable without a backend.
type session struct {
	version                   int
	timeline                  *Timeline
	frames                    uint32
	quality                   string
	double                    bool
	setup                     string
	streams                   []stream
	lostStreams, lostSwitches uint64
}

func (s *session) parse(data []byte) error {
	var mode string
	var started time.Time
	if !utf8.Valid(data) || !json.Valid(data) || object(data, map[string]any{
		"version": &s.version, "timeline": &s.timeline, "mode": &mode, "started_at": &started, "requested_frames": &s.frames,
		"quality": &s.quality, "requested_2x": &s.double, "setup_error": &s.setup, "streams": &s.streams,
		"streams_dropped": &s.lostStreams, "switches_dropped": &s.lostSwitches,
	}, "setup_error", "quality", "timeline") != nil || mode != "library" || len(s.streams) > 64 ||
		(s.version != 4 && s.version != 6) || (s.timeline != nil) != (s.version == 6) ||
		s.quality != "" && (s.double || s.quality != "4" && s.quality != "auto") ||
		s.setup != "" && (s.setup != "model" || len(s.streams) != 0) {
		return invalid
	}
	switch s.frames {
	case 64, 128, 256, 512:
	default:
		return invalid
	}
	requests := 0
	for i, st := range s.streams {
		if s.version == 4 && (st.capture != nil || st.playback != nil) || (st.states != nil) != (s.version == 6) || st.states != nil &&
			(!st.states.valid(st, s.frames, true) || !st.states.matchesStream(st, s.lostSwitches)) {
			return invalid
		}
		if s.quality == "" {
			if st.factor != 0 {
				return invalid
			}
		} else if (st.factor != 1 && st.factor != 4 && !(st.factor == 2 && s.quality == "auto")) || (st.factor == 1) != (st.delay == 0) {
			return invalid
		}
		requests += len(st.switches)
		if requests > 128 || !st.normal.valid(st, s.frames) {
			return invalid
		}
		if i > 0 {
			prev := s.streams[i-1]
			if !prev.restart || st.open != 0 && st.open < prev.closed || prev.elapsed != 0 && (st.started == 0 || prev.elapsed != st.started-prev.closing) {
				return invalid
			}
		}
		last := st.open
		for j, x := range st.switches {
			if x.request < last || x.request > st.closed || !x.load.valid(st, s.frames) ||
				(x.outcome == "fallback" || x.outcome == "stopped") && (!st.restart || j != len(st.switches)-1) {
				return invalid
			}
			last = x.request
		}
	}
	if s.timeline != nil && !s.timeline.valid(s.frames, s.streams, s.lostStreams, false) {
		return invalid
	}
	return nil
}

type stream struct {
	capture, playback                       *BufferAttributes
	states                                  *states
	open, started, closing, closed, elapsed time.Duration
	in, out                                 *uint32
	factor, delay                           uint32
	fault                                   *event
	normal                                  load
	switches                                []change
	restart                                 bool
}

func (s *stream) UnmarshalJSON(data []byte) error {
	if object(data, map[string]any{
		"capture_bytes": &s.capture, "playback_bytes": &s.playback, "states": &s.states, "open_at_ns": &s.open, "started_at_ns": &s.started, "closing_at_ns": &s.closing, "closed_at_ns": &s.closed,
		"input_period_frames": &s.in, "output_period_frames": &s.out, "nam_factor": &s.factor, "nam_delay_samples": &s.delay,
		"first_audio_error": &s.fault, "non_transition": &s.normal, "switches": &s.switches,
		"restart_requested": &s.restart, "restart_ns": &s.elapsed,
	}, "started_at_ns", "closing_at_ns", "restart_ns", "nam_factor", "states", "capture_bytes", "playback_bytes") != nil ||
		s.open < 0 || s.closed < s.open || s.started != 0 && (s.started < s.open || s.started > s.closed) ||
		s.closing != 0 && (s.closing < max(s.open, s.started) || s.closing > s.closed) ||
		s.elapsed < 0 || s.elapsed != 0 && (!s.restart || s.closing == 0) {
		return invalid
	}
	if s.fault != nil {
		if s.fault.at < uint64(s.open) || s.fault.at > uint64(s.closed) {
			return invalid
		}
		switch s.fault.kind {
		case "model", "open":
			if s.started != 0 {
				return invalid
			}
		case "buffer", "inference", "stopped", "close":
		default:
			return invalid
		}
	}
	return nil
}

type change struct {
	request, fade, applied    time.Duration
	live                      bool
	preflight, abort, outcome string
	load                      load
}

func (x *change) UnmarshalJSON(data []byte) error {
	if object(data, map[string]any{
		"requested_at_ns": &x.request, "live": &x.live, "preflight": &x.preflight,
		"fade_start_ns": &x.fade, "applied_at_ns": &x.applied, "abort": &x.abort,
		"outcome": &x.outcome, "transition": &x.load,
	}, "fade_start_ns", "applied_at_ns", "abort") != nil {
		return invalid
	}
	switch x.preflight {
	case "not_evaluated", "admitted", "delay_mismatch", "factor_mismatch", "inactive", "bypass", "unassessed", "over_budget", "probe_error":
	default:
		return invalid
	}
	switch x.abort {
	case "", "short_block", "deadline", "muted", "not_started":
	default:
		return invalid
	}
	if x.load.count > 0 && x.load.end < x.request || x.fade != 0 && (x.fade < x.load.first || x.fade > x.load.end) ||
		(x.applied != 0) != (x.outcome == "gapless") {
		return invalid
	}
	switch x.outcome {
	case "gapless":
		if !x.live || x.preflight != "admitted" || x.abort != "" || x.fade == 0 || x.applied != x.load.end {
			return invalid
		}
	case "fallback", "stopped":
		if x.live != (x.outcome == "fallback") {
			return invalid
		}
	case "incomplete":
	default:
		return invalid
	}
	return nil
}

type load struct {
	thread                            threadLoad
	total, first, end, peak, p99, gap time.Duration
	min, max                          uint32
	count, over, gaps                 uint64
}

func (l *load) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{
		"thread": &l.thread, "go_total_ns": &l.total, "min_frames": &l.min, "max_frames": &l.max, "callbacks": &l.count,
		"first_start_ns": &l.first, "last_end_ns": &l.end, "go_max_ns": &l.peak, "go_p99_ns": &l.p99,
		"go_over_budget": &l.over, "interval_max_ns": &l.gap, "interval_over_budget": &l.gaps,
	}, "first_start_ns", "last_end_ns", "thread")
}

func (l load) valid(s stream, frames uint32) bool {
	if l.count == 0 {
		return l == (load{})
	}
	// Check total <= count * peak without overflowing on malformed input.
	if l.total > 0 && (l.peak <= 0 || uint64((l.total-1)/l.peak)+1 > l.count) {
		return false
	}
	// The previous block can belong to another group even for a single sample.
	return l.thread.valid(l.count, l.over, l.peak) && l.min > 0 && l.min <= l.max && l.max <= frames && l.first >= s.open && l.end >= l.first && l.end <= s.closed &&
		l.p99 >= 0 && l.p99 <= l.peak && l.peak <= l.total && l.total <= l.end-l.first &&
		l.gap >= 0 && l.gap <= l.end && l.over <= l.count && l.gaps <= l.count &&
		(l.gaps == 0 || l.gap > 0) && (l.over == 0 || l.peak > 0)
}

func (s *session) render(b *bytes.Buffer) error {
	counts := map[string]int{}
	for _, st := range s.streams {
		for _, x := range st.switches {
			counts[x.outcome]++
		}
	}
	request := fmt.Sprintf("requested_2x=%t", s.double)
	if s.quality != "" {
		request = "quality=" + s.quality
	}
	fmt.Fprintf(b, "v%d library requested_frames=%d %s streams=%d streams_dropped=%d switches_dropped=%d\n", s.version, s.frames, request, len(s.streams), s.lostStreams, s.lostSwitches)
	if s.setup != "" {
		fmt.Fprintf(b, "setup_error=%s\n", s.setup)
	}
	fmt.Fprintf(b, "gapless=%d fallback=%d stopped=%d incomplete=%d\n", counts["gapless"], counts["fallback"], counts["stopped"], counts["incomplete"])
	fmt.Fprintln(b, "Switch times from request (block estimates)")
	for i, st := range s.streams {
		restart, fault, result := "—", "—", "—"
		if st.elapsed != 0 {
			restart, result = ms(st.elapsed), "started"
		} else if st.restart {
			result = "unknown"
			if i+1 < len(s.streams) {
				next := s.streams[i+1]
				if next.started != 0 {
					result = "started"
				} else if next.fault != nil && next.fault.kind == "open" {
					result = "open_error"
				}
			}
		}
		if st.fault != nil {
			fault = st.fault.kind + "@" + ms(time.Duration(st.fault.at))
		}
		fmt.Fprintf(b, "\nstream %d IN=%s OUT=%s nam_delay_samples=%d first_error@ms=%s\n", i+1, period(st.in), period(st.out), st.delay, fault)
		st.capture.render(b, "IN")
		st.playback.render(b, "OUT")
		if st.factor != 0 {
			fmt.Fprintf(b, "NAM %dx\n", st.factor)
		}
		fmt.Fprintf(b, "restart_requested=%t restart_ms=%s result=%s\n", st.restart, restart, result)
		t := loadTable(b)
		st.normal.row(t, "non_transition")
		for j, x := range st.switches {
			x.load.row(t, fmt.Sprintf("transition#%d", j+1))
		}
		if st.states != nil {
			st.states.rows(t, true)
		} else {
			fmt.Fprintln(t, "mute_split=—")
		}
		if err := t.Flush(); err != nil {
			return err
		}
		for j, x := range st.switches {
			abort := x.abort
			if abort == "" {
				abort = "—"
			}
			since := func(at time.Duration) string {
				if at == 0 || at < x.request {
					return "—"
				}
				return ms(at - x.request)
			}
			fmt.Fprintf(b, "#%d request_ms=%s live=%t outcome=%s preflight=%s abort=%s to_fade_ms=%s to_applied_ms=%s\n", j+1, ms(x.request), x.live, x.outcome, x.preflight, abort, since(x.fade), since(x.applied))
		}
	}
	return nil
}

func (l load) row(w io.Writer, name string) {
	if l.count == 0 {
		fmt.Fprintf(w, "%s\t0\t—\t—\t—\t—\t—\t—\t—\t%s\n", name, l.thread.columns(l.peak))
		return
	}
	gap := "—\t—"
	if l.gap != 0 || l.gaps != 0 {
		gap = fmt.Sprintf("%s\t%d", ms(l.gap), l.gaps)
	}
	fmt.Fprintf(w, "%s\t%d\t%d-%d\t%.3f\t%s\t%s\t%d\t%s\t%s\n", name, l.count, l.min, l.max, float64(l.total)/float64(l.count)/1e6, ms(l.p99), ms(l.peak), l.over, gap, l.thread.columns(l.peak))
}
