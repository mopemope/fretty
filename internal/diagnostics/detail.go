package diagnostics

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"text/tabwriter"
	"time"
)

// Summary accepts fixed v5 or Library v4/v6. Legacy fixed reports use Compare.
func Summary(w io.Writer, path string) error {
	return SummaryWithNodes(w, path, "")
}

func renderReport(b *bytes.Buffer, data []byte) (*Timeline, error) {
	var header struct {
		Version int `json:"version"`
	}
	if json.Unmarshal(data, &header) != nil {
		return nil, invalid
	}
	switch header.Version {
	case 1, 2, 3:
		return nil, errors.New("Use diagnostics compare for fixed v1–v3 reports")
	case 4, 6:
		var s session
		if err := s.parse(data); err != nil {
			return nil, err
		}
		return s.timeline, s.render(b)
	case 5:
		var r report
		if err := r.parse(data); err != nil {
			return nil, err
		}
		return r.timeline, r.render(b)
	default:
		return nil, invalid
	}
}

// SummaryWithNodes compares optional, anonymized node samples after recording.
// Buffer both tables so an invalid second file leaves no partial output.
func SummaryWithNodes(w io.Writer, path, nodes string) error {
	return SummaryWindow(w, path, nodes, DefaultBeforeMS)
}

const DefaultBeforeMS = 2000

func ValidBeforeMS(ms int) bool { return ms >= 1 && ms <= 60000 }

func SummaryWindow(w io.Writer, path, nodes string, beforeMS int) error {
	if !ValidBeforeMS(beforeMS) {
		return errors.New("Invalid marker window")
	}
	data, err := readData(path)
	var b bytes.Buffer
	var timeline *Timeline
	if err == nil {
		timeline, err = renderReport(&b, data)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", strconv.QuoteToASCII(path), err)
	}
	if timeline == nil {
		fmt.Fprintln(&b, "Recent overruns and audible markers: — (not recorded)")
	} else if err := timeline.render(&b); err != nil {
		return err
	}
	var samples []nodeSample
	if nodes != "" {
		raw, err := readData(nodes)
		if err != nil {
			return fmt.Errorf("Node statistics: %w", err)
		}
		if samples, err = renderNodes(&b, raw, timeline); err != nil {
			return err
		}
	}
	if timeline != nil {
		timeline.renderMarkers(&b, time.Duration(beforeMS)*time.Millisecond, samples)
	}
	_, err = b.WriteTo(w)
	return err
}

func (r report) render(b *bytes.Buffer) error {
	callback := "fixed"
	if r.variable {
		callback = "variable"
	}
	fmt.Fprintf(b, "v%d %s/%s %s source=%s requested_frames=%d IN=%s OUT=%s NAM=%s\n",
		r.version, r.ui, r.mode, callback, r.source, r.request, period(r.in), period(r.out), r.nam)
	r.capture.render(b, "IN")
	r.playback.render(b, "OUT")
	fmt.Fprintf(b, "unmute_~ms=%s events_lost=%d mute_lost=%d\n", r.unmuted(), r.dropped, r.lost)
	if r.fault != nil {
		fmt.Fprintf(b, "first_error@ms=%s@%s\n", r.fault.kind, ms(time.Duration(r.fault.at)))
	}
	t := loadTable(b)
	all := load{count: r.count, min: r.min, max: r.max, total: r.states.muted.total + r.states.unmuted.total,
		p99: r.p99, peak: r.peak, over: r.over, gap: r.gap, gaps: r.gaps, thread: r.thread}
	all.row(t, "all")
	r.states.rows(t, false)
	if err := t.Flush(); err != nil {
		return err
	}
	return r.renderFrames(b, callback)
}

func loadTable(w io.Writer) *tabwriter.Writer {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "group\tcallbacks\tframes\tGo_avg_ms\tGo_p99_ms\tGo_max_ms\tGo_over\tgap_max_ms\tgap_over\t"+threadColumns)
	return t
}

func (h Timeline) render(b *bytes.Buffer) error {
	fmt.Fprintf(b, "\nend_ms=%s recent=%d overwritten=%d markers=%d markers_overwritten=%d\n", ms(h.End), len(h.Recent), h.Overwritten, len(h.Markers), h.MarkersOverwritten)
	t := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
	if len(h.Recent) > 0 {
		fmt.Fprintln(t, "start_ms\tstream\tgroup\tframes\tGo_ms\tCPU_ms\toff_CPU_ms\tprev_frames\tinterval_ms\tbetween_ms")
	}
	for _, e := range h.Recent {
		state, cpu, off := e.details()
		prev, gap, between := "—", "—", "—"
		if e.Previous != 0 {
			prev, gap, between = fmt.Sprint(e.Previous), ms(e.Interval), ms(e.Between)
		}
		fmt.Fprintf(t, "%s\t%d\t%s\t%d\t%s\t%s\t%s\t%s\t%s\t%s\n", ms(e.At), e.Stream, state, e.Frames, ms(e.Go), cpu, off, prev, gap, between)
	}
	if err := t.Flush(); err != nil {
		return err
	}
	for _, m := range h.Markers {
		fmt.Fprintf(b, "heard_ms=%s stream=%d\n", ms(m.At), m.Stream)
	}
	return nil
}

// Node numbers are local aliases. No node names, raw pw-top text or identifiers
// are accepted. The caller aligns sample times to the report's started_at.
type nodeSample struct {
	at   time.Duration
	node uint32
	err  uint64
}

func (s *nodeSample) UnmarshalJSON(data []byte) error {
	if object(data, map[string]any{"at_ms": &s.at, "node": &s.node, "err": &s.err}) != nil ||
		s.node == 0 || s.node > 64 || s.at < 0 || s.at > (1<<63-1)/time.Millisecond {
		return invalid
	}
	s.at *= time.Millisecond
	return nil
}

func renderNodes(b *bytes.Buffer, data []byte, h *Timeline) ([]nodeSample, error) {
	var rows []nodeSample
	bad := errors.New("Invalid node statistics. Use 1–4096 numeric samples in increasing time order per node")
	if json.Unmarshal(data, &rows) != nil || len(rows) == 0 || len(rows) > 4096 {
		return nil, bad
	}
	previous := map[uint32]nodeSample{}
	t := tabwriter.NewWriter(b, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "node\tfrom_ms\tto_ms\tERR_delta\trecent_starts\theard_marks")
	for _, s := range rows {
		from, delta, recent, heard := "—", "—", "—", "—"
		if prev, ok := previous[s.node]; ok {
			if s.at <= prev.at {
				return nil, bad
			}
			from = ms(prev.at)
			if s.err >= prev.err {
				delta = fmt.Sprint(s.err - prev.err)
			}
			if h != nil && s.at <= h.End {
				if h.Overwritten == 0 || prev.at >= h.Recent[0].At {
					n := 0
					for _, e := range h.Recent {
						if prev.at < e.At && e.At <= s.at {
							n++
						}
					}
					recent = fmt.Sprint(n)
				}
				if h.MarkersOverwritten == 0 || prev.at >= h.Markers[0].At {
					n := 0
					for _, m := range h.Markers {
						if prev.at < m.At && m.At <= s.at {
							n++
						}
					}
					heard = fmt.Sprint(n)
				}
			}
		}
		fmt.Fprintf(t, "%d\t%s\t%s\t%s\t%s\t%s\n", s.node, from, ms(s.at), delta, recent, heard)
		previous[s.node] = s
	}
	return rows, t.Flush()
}

func (e Incident) details() (string, string, string) {
	state := "steady"
	if e.Transition {
		state = "transition"
	}
	if e.Muted {
		state += "_muted"
	} else {
		state += "_unmuted"
	}
	cpu, off := "—", "—"
	if e.CPU >= 0 {
		cpu, off = ms(e.CPU), ms(e.Go-e.CPU)
	}
	return state, cpu, off
}
