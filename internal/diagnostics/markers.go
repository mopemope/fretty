package diagnostics

import (
	"bytes"
	"fmt"
	"time"
)

// The marker is a key press, possibly well after the audible event. Only
// retained starts on the same stream are candidates. Never add overlapping
// windows to the session totals.
func (h Timeline) renderMarkers(b *bytes.Buffer, before time.Duration, nodes []nodeSample) {
	if len(h.Markers) == 0 {
		return
	}
	fmt.Fprintf(b, "\nBefore each key press (up to %d ms, newest first). Timing alone cannot identify XRUNs or causes.\n", before.Milliseconds())
	for i, m := range h.Markers {
		from := max(0, m.At-before)
		fmt.Fprintf(b, "Mark %d stream=%d heard_ms=%s from_ms=%s\n", i+1, m.Stream, ms(m.At), ms(from))
		partial := h.Overwritten > 0 && from <= h.Recent[0].At && m.Stream <= h.Recent[0].Stream
		if partial {
			fmt.Fprintln(b, "  History incomplete (overwritten) · earlier incidents unknown")
		}
		found, over, gap, transition := false, false, false, false
		for j := len(h.Recent) - 1; j >= 0; j-- {
			e := h.Recent[j]
			if e.Stream != m.Stream || e.At < from || e.At > m.At {
				continue
			}
			found = true
			budget := time.Duration(e.Frames) * time.Second / 48000
			late := e.Previous > 0 && e.Interval >= 2*(time.Duration(e.Previous)*time.Second/48000)
			state, cpu, off := e.details()
			if !e.Muted {
				over = over || e.Go > budget
				gap = gap || late
				transition = transition || e.Transition
			}
			fmt.Fprintf(b, "  %s ms before · %s · frames=%d Go_ms=%s budget_ms=%s CPU_ms=%s off_CPU_ms=%s", ms(m.At-e.At), state, e.Frames, ms(e.Go), ms(budget), cpu, off)
			if e.Go > budget {
				fmt.Fprint(b, " processing_overrun")
			}
			if e.Previous > 0 {
				fmt.Fprintf(b, " prev_frames=%d interval_ms=%s between_ms=%s", e.Previous, ms(e.Interval), ms(e.Between))
			}
			if late {
				fmt.Fprint(b, " long_interval")
			}
			fmt.Fprintln(b)
		}
		if !found && !partial {
			fmt.Fprintln(b, "  No retained incident starts in this window")
		}
		markerNodes(b, m.At, nodes)
		switch {
		case transition:
			fmt.Fprintln(b, "  Check switch admission, fade and restart separately.")
		case over:
			fmt.Fprintln(b, "  Compare bypass and the same Rig at fixed block size.")
		case gap:
			fmt.Fprintln(b, "  Compare callback spacing with server activity.")
		default:
			fmt.Fprintln(b, "  Check node samples and marker timing.")
		}
	}
}

// External counters cover (previous, current]. Give the actual interval
// containing the key press, never interpolate a count for the lookback.
func markerNodes(b *bytes.Buffer, at time.Duration, rows []nodeSample) {
	var prev [65]nodeSample
	matched := false
	for _, s := range rows {
		p := prev[s.node]
		if p.node != 0 && p.at < at && at <= s.at {
			delta := "— (reset)"
			if s.err >= p.err {
				delta = fmt.Sprint(s.err - p.err)
			}
			fmt.Fprintf(b, "  At key press: node=%d (%s, %s] ms ERR_delta=%s\n", s.node, ms(p.at), ms(s.at), delta)
			matched = true
		}
		prev[s.node] = s
	}
	if !matched {
		fmt.Fprintln(b, "  Node interval at key press: —")
	}
}
