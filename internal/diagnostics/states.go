package diagnostics

import (
	"fmt"
	"io"
	"time"
)

type states struct {
	muted, unmuted, switchMuted, switchUnmuted load
}

func (s *states) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{
		"steady_muted": &s.muted, "steady_unmuted": &s.unmuted,
		"transition_muted": &s.switchMuted, "transition_unmuted": &s.switchUnmuted,
	})
}

func (s states) valid(st stream, frames uint32, library bool) bool {
	if !library && (s.switchMuted != (load{}) || s.switchUnmuted != (load{})) {
		return false
	}
	return s.muted.valid(st, frames) && s.unmuted.valid(st, frames) &&
		s.switchMuted.valid(st, frames) && s.switchUnmuted.valid(st, frames)
}

func sumIs(a, b, total uint64) bool { return a <= total && b == total-a }

func (s states) matchesSteady(n load) bool {
	m, u := s.muted, s.unmuted
	smallest := min(m.min, u.min)
	if smallest == 0 {
		smallest = max(m.min, u.min)
	}
	return sumIs(m.count, u.count, n.count) && sumIs(m.over, u.over, n.over) &&
		sumIs(m.gaps, u.gaps, n.gaps) && max(m.peak, u.peak) == n.peak &&
		smallest == n.min && max(m.max, u.max) == n.max &&
		max(m.gap, u.gap) == n.gap && max(m.end, u.end) == n.end &&
		sumIs(m.thread.samples, u.thread.samples, n.thread.samples) &&
		sumIs(m.thread.half, u.thread.half, n.thread.half) &&
		sumIs(m.thread.low, u.thread.low, n.thread.low)
}

func (s states) matchesFixed(r *report) bool {
	return s.muted.total <= r.end-s.unmuted.total && s.matchesSteady(load{
		count: r.count, over: r.over, gaps: r.gaps, min: r.min, max: r.max, peak: r.peak, gap: r.gap, end: r.end, thread: r.thread,
	})
}

func (s states) matchesStream(st stream, lost uint64) bool {
	if !s.matchesSteady(st.normal) || s.muted.total != st.normal.total-s.unmuted.total {
		return false
	}
	// Even requests past the detail limit contribute to the transition groups.
	m, u := s.switchMuted, s.switchUnmuted
	count := m.count + u.count
	if count < m.count {
		return false
	}
	for _, x := range st.switches {
		if x.load.count > count {
			return false
		}
		count -= x.load.count
	}
	return count == 0 || lost > 0
}

func (s *states) columns() string {
	if s == nil {
		return "—\t—\t—\t—\t—\t—"
	}
	u := s.unmuted
	if u.count == 0 {
		return fmt.Sprintf("%d\t0\t—\t—\t—\t—", s.muted.count)
	}
	gaps := "—"
	if u.gap != 0 {
		gaps = fmt.Sprint(u.gaps)
	}
	return fmt.Sprintf("%d\t%d\t%s\t%s\t%d\t%s", s.muted.count, u.count, ms(u.p99), ms(u.peak), u.over, gaps)
}

func (s states) rows(w io.Writer, library bool) {
	s.muted.row(w, "steady_muted")
	s.unmuted.row(w, "steady_unmuted")
	if library {
		s.switchMuted.row(w, "transition_muted")
		s.switchUnmuted.row(w, "transition_unmuted")
	}
}

func (t Timeline) valid(frames uint32, streams []stream, lost uint64, fixed bool) bool {
	if len(streams) > 0 && t.End < streams[len(streams)-1].closed {
		return false
	}
	inStream := func(number uint64, at time.Duration, elapsed time.Duration, marker bool) bool {
		if number == 0 || at < 0 || elapsed < 0 || at > t.End || elapsed > t.End-at {
			return false
		}
		if number > uint64(len(streams)) {
			return number-uint64(len(streams)) <= lost && len(streams) == 64 && at >= streams[63].closed
		}
		st := streams[number-1]
		// The control loop may mark a gap after the final good callback.
		return at >= st.open && (fixed && marker || at <= st.closed && elapsed <= st.closed-at)
	}
	for i, m := range t.Markers {
		if !inStream(m.Stream, m.At, 0, true) || i > 0 && (m.At < t.Markers[i-1].At || m.Stream < t.Markers[i-1].Stream) {
			return false
		}
	}
	for i, e := range t.Recent {
		if !inStream(e.Stream, e.At, e.Go, false) || i > 0 && (e.At < t.Recent[i-1].At || e.Stream < t.Recent[i-1].Stream) ||
			e.Frames == 0 || e.Frames > frames || e.Previous > frames || e.CPU < -1 || e.CPU > e.Go || fixed && e.Transition ||
			e.Interval < 0 || e.Interval > e.At || e.Between < 0 || e.Between > e.Interval || e.Previous == 0 && e.Interval != 0 {
			return false
		}
		if e.Stream <= uint64(len(streams)) {
			st := streams[e.Stream-1]
			l := st.states.unmuted
			if e.Transition && e.Muted {
				l = st.states.switchMuted
			} else if e.Transition {
				l = st.states.switchUnmuted
			} else if e.Muted {
				l = st.states.muted
			}
			if e.At-e.Interval < st.open || e.At < l.first || e.At+e.Go > l.end ||
				e.Frames < l.min || e.Frames > l.max || e.Go > l.peak || e.Interval > l.gap {
				return false
			}
		}
		if e.Go <= time.Duration(e.Frames)*time.Second/48000 &&
			(e.Previous == 0 || e.Interval < 2*(time.Duration(e.Previous)*time.Second/48000)) {
			return false
		}
	}
	return true
}
