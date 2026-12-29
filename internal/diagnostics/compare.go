// Package diagnostics reads completed v1–v6 reports without an audio backend.
package diagnostics

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"syscall"
	"text/tabwriter"
	"time"
	"unicode/utf8"
)

const limit = 1 << 20

var invalid = errors.New("Invalid diagnostics JSON. Check format and values")

// Consume each required field exactly once, including escaped spellings.
// Unlike decoding into a struct this also rejects case aliases and scalar nulls.
func object(data []byte, fields map[string]any, optional ...string) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if t, e := d.Token(); e != nil || t != json.Delim('{') {
		return invalid
	}
	for d.More() {
		k, e := d.Token()
		if e != nil {
			return invalid
		}
		key, ok := k.(string)
		dst := fields[key]
		if !ok || dst == nil {
			return invalid
		}
		delete(fields, key)
		var raw json.RawMessage
		if d.Decode(&raw) != nil {
			return invalid
		}
		if string(raw) == "null" {
			switch dst.(type) {
			case **uint32, **event:
			default:
				return invalid
			}
		}
		if json.Unmarshal(raw, dst) != nil {
			return invalid
		}
	}
	for _, key := range optional {
		delete(fields, key)
	}
	if _, e := d.Token(); e != nil || len(fields) != 0 {
		return invalid
	}
	return nil
}

type event struct {
	at   uint64
	kind string
}

func (e *event) UnmarshalJSON(data []byte) error {
	if object(data, map[string]any{"at_ns": &e.at, "kind": &e.kind}) != nil || e.at > 1<<63-1 {
		return invalid
	}
	return nil
}

type oversampling struct {
	auto      bool
	requested uint32
	applied   *uint32
	reason    string
}

func (n *oversampling) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{
		"auto": &n.auto, "requested": &n.requested, "applied": &n.applied, "fallback_reason": &n.reason,
	}, "auto")
}

func (n oversampling) valid(r *report, hasEvents bool) bool {
	if n.requested != 4 && (n.auto || n.requested != 1 && n.requested != 2) {
		return false
	}
	if r.fault != nil && r.fault.kind == "model" {
		return r.count == 0 && n.applied == nil && n.reason == "none"
	}
	if n.applied == nil {
		// A cancelled startup preflight emits no applied factor, fault, or device periods.
		cancelled := r.count == 0 && r.fault == nil && r.in == nil && r.out == nil && !hasEvents && r.dropped == 0 && n.reason == "none"
		return cancelled || r.mode == "rig" && n.reason == "no_nam"
	}
	if *n.applied == n.requested {
		return n.reason == "none"
	}
	if n.auto && *n.applied == 2 {
		return n.reason == "over_budget"
	}
	return n.requested > 1 && *n.applied == 1 && (n.reason == "unassessed" || n.reason == "over_budget")
}

func (n oversampling) String() string {
	if n.requested == 0 {
		return "—"
	}
	applied := "—"
	if n.applied != nil {
		applied = fmt.Sprintf("%dx", *n.applied)
	}
	if n.reason != "none" {
		applied += "/" + n.reason
	}
	if n.auto {
		return "Auto→" + applied
	}
	return fmt.Sprintf("%dx→%s", n.requested, applied)
}

type report struct {
	frames                           []FrameLoad
	variable                         bool
	capture, playback                *BufferAttributes
	version                          int
	source                           string
	states                           *states
	timeline                         *Timeline
	thread                           threadLoad
	nam                              oversampling
	ui, mode                         string
	request, min, max                uint32
	in, out                          *uint32
	count, over, gaps, dropped, lost uint64
	p99, peak, gap, end              time.Duration
	changes                          []event
	fault                            *event
}

func (r *report) parse(data []byte) error {
	var header struct {
		Version int    `json:"version"`
		Mode    string `json:"mode"`
	}
	var start time.Time
	var peakAt, gapAt time.Duration
	var events []event
	if !utf8.Valid(data) || json.Unmarshal(data, &header) != nil || header.Version < 1 {
		return invalid
	}
	// Check the version before the field set so a v4 library report gets
	// this message instead of an unknown-field error.
	if header.Version > 3 && header.Version != 5 {
		return errors.New("Unsupported diagnostics version")
	}
	fields := map[string]any{
		"thread": &r.thread, "version": &header.Version, "started_at": &start, "ui": &r.ui, "mode": &r.mode,
		"requested_frames": &r.request, "input_period_frames": &r.in, "output_period_frames": &r.out,
		"callbacks": &r.count, "min_frames": &r.min, "max_frames": &r.max,
		"go_max_ns": &r.peak, "go_max_at_ns": &peakAt, "go_p99_ns": &r.p99, "go_over_budget": &r.over,
		"interval_max_ns": &r.gap, "interval_max_at_ns": &gapAt, "interval_over_budget": &r.gaps,
		"mute_changes": &r.changes, "mute_changes_dropped": &r.lost, "last_block_end_ns": &r.end,
		"events": &events, "events_dropped": &r.dropped, "first_audio_error": &r.fault,
	}
	if header.Version == 5 {
		fields["source"] = &r.source
		fields["variable_callback"] = &r.variable
		fields["frame_loads"] = &r.frames
		fields["capture_bytes"] = &r.capture
		fields["playback_bytes"] = &r.playback
		fields["states"] = &r.states
		fields["timeline"] = &r.timeline
	}
	if header.Version == 3 || header.Version == 5 && header.Mode != "bypass" {
		fields["nam_oversampling"] = &r.nam
	}
	if err := object(data, fields, "thread", "variable_callback", "frame_loads", "capture_bytes", "playback_bytes"); err != nil {
		return err
	}
	r.version = header.Version
	switch r.request {
	case 64, 128, 256, 512:
	default:
		return invalid
	}
	limitFrames := r.request
	if r.variable {
		if r.ui != "line" || r.source != "input" {
			return invalid
		}
		limitFrames = MaxVariableFrames
	}
	switch header.Version {
	case 1:
		if r.mode == "rig" {
			return invalid
		}
	case 2:
		if r.mode != "rig" {
			return invalid
		}
	case 5:
		st := stream{closed: r.end, states: r.states}
		if r.source != "input" && (r.source != "riff" || r.ui != "tui") ||
			!r.states.valid(st, limitFrames, false) || !r.states.matchesFixed(r) || !r.validFrames() ||
			!r.timeline.valid(limitFrames, []stream{st}, 0, true) {
			return invalid
		}
		if r.mode == "bypass" {
			break
		}
		fallthrough
	case 3:
		if r.mode == "bypass" || !r.nam.valid(r, len(events) != 0) {
			return invalid
		}
	}
	if !r.thread.valid(r.count, r.over, r.peak) || (r.ui != "line" && r.ui != "tui") || (r.mode != "rig" && r.mode != "nam" && r.mode != "bypass") ||
		min(r.p99, r.peak, r.gap, r.end, peakAt, gapAt) < 0 || r.p99 > r.peak || peakAt > r.end || gapAt > r.end ||
		r.over > r.count || r.gaps > 0 && r.gaps >= r.count || r.min > r.max || r.max > limitFrames ||
		r.peak > peakAt || r.gap > gapAt || (r.count < 2 && r.gap != 0) ||
		len(events) > 1024 || len(r.changes) > 256 || uint64(len(r.changes)) > r.count {
		return invalid
	}
	if r.count == 0 {
		if r.max != 0 || r.end != 0 || r.peak != 0 || r.gap != 0 || r.lost != 0 {
			return invalid
		}
	} else if r.min == 0 || len(r.changes) == 0 {
		return invalid
	}
	for i, e := range r.changes {
		if e.at > uint64(r.end) || (e.kind != "mute" && e.kind != "unmute") || i > 0 && (e.at < r.changes[i-1].at || e.kind == r.changes[i-1].kind) {
			return invalid
		}
	}
	for _, e := range events {
		switch e.kind {
		case "zero_frames", "interval_over_budget", "go_over_budget":
		default:
			return invalid
		}
	}
	if r.fault != nil {
		switch r.fault.kind {
		case "model", "open", "buffer", "inference", "stopped", "close":
		default:
			return invalid
		}
	}
	return nil
}

func readData(path string) ([]byte, error) {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("Specify a regular file")
	}
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, errors.New("Cannot open file")
	}
	defer f.Close()
	info, err = f.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, invalid
	}
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, errors.New("Cannot read file")
	}
	if len(data) > limit {
		return nil, errors.New("File exceeds 1 MiB")
	}
	return data, nil
}

func read(path string) (report, error) {
	var r report
	data, err := readData(path)
	if err != nil {
		return r, err
	}
	err = r.parse(data)
	return r, err
}

func ms(t time.Duration) string { return fmt.Sprintf("%.3f", float64(t)/1e6) }
func period(n *uint32) string {
	if n == nil || *n == 0 {
		return "—"
	}
	return fmt.Sprint(*n)
}
func (r report) unmuted() string {
	if r.count == 0 || r.lost != 0 {
		return "—"
	}
	var total time.Duration
	for i, e := range r.changes {
		if e.kind == "unmute" {
			end := r.end
			if i+1 < len(r.changes) {
				end = time.Duration(r.changes[i+1].at)
			}
			total += end - time.Duration(e.at)
		}
	}
	return ms(total)
}

// Compare preserves argument order and emits no partial table on input errors.
func Compare(w io.Writer, paths []string) error {
	var buf, details bytes.Buffer
	t := tabwriter.NewWriter(&buf, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "UI/mode\treq\tIN\tOUT\tcallbacks\tframes\tGo_p99_ms\tGo_max_ms\tGo_over\tGo_%\tgap_max_ms\tgap_over\tunmute_~ms\tevents_lost\tmute_lost\tfirst_error@ms\t"+threadColumns+"\tsource\tmuted_n\tunmuted_n\tunmuted_p99_ms\tunmuted_max_ms\tunmuted_over\tunmuted_gap_over\tNAM_req→applied\tfile")
	for _, path := range paths {
		name := strconv.QuoteToASCII(path)
		r, err := read(path)
		if err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if err := r.renderFrames(&details, name); err != nil {
			return err
		}
		stats := "—\t—\t—\t—\t—"
		gap := "—\t—"
		if r.count != 0 {
			stats = fmt.Sprintf("%d-%d\t%s\t%s\t%d\t%.3f", r.min, r.max, ms(r.p99), ms(r.peak), r.over, 100*float64(r.over)/float64(r.count))
			if r.gap != 0 || r.gaps != 0 {
				gap = fmt.Sprintf("%s\t%d", ms(r.gap), r.gaps)
			}
		}
		fault := "—"
		if r.fault != nil {
			fault = r.fault.kind + "@" + ms(time.Duration(r.fault.at))
		}
		source := r.source
		if r.variable {
			source += "/variable"
		}
		if source == "" {
			source = "—"
		}
		fmt.Fprintf(t, "%s/%s\t%d\t%s\t%s\t%d\t%s\t%s\t%s\t%d\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n",
			r.ui, r.mode, r.request, period(r.in), period(r.out), r.count, stats, gap, r.unmuted(), r.dropped, r.lost,
			fault, r.thread.columns(r.peak), source, r.states.columns(), r.nam, name)
	}
	if err := t.Flush(); err != nil {
		return err
	}
	_, err := io.Copy(w, io.MultiReader(&buf, &details))
	return err
}
