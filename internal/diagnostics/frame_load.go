package diagnostics

import (
	"fmt"
	"io"
	"text/tabwriter"
	"time"
)

// FrameLoad describes successful line callbacks of one size and mute state.
// Keep nanoseconds in the report so rounding never changes an overrun.
type FrameLoad struct {
	Frames uint32        `json:"frames"`
	Muted  bool          `json:"muted"`
	Count  uint64        `json:"callbacks"`
	P99    time.Duration `json:"go_p99_ns"`
	Peak   time.Duration `json:"go_max_ns"`
	Over   uint64        `json:"go_over_budget"`
}

func (f *FrameLoad) UnmarshalJSON(data []byte) error {
	return object(data, map[string]any{
		"frames": &f.Frames, "muted": &f.Muted, "callbacks": &f.Count,
		"go_p99_ns": &f.P99, "go_max_ns": &f.Peak, "go_over_budget": &f.Over,
	})
}

func (f FrameLoad) period() time.Duration {
	return time.Duration(f.Frames) * time.Second / 48000
}

func (r report) validFrames() bool {
	if r.frames == nil {
		return true // earlier v5 reports
	}
	if r.ui != "line" || r.source != "input" || len(r.frames) == 0 || len(r.frames) > 2*MaxVariableFrames {
		return false
	}
	for _, muted := range []bool{true, false} {
		state := r.states.unmuted
		if muted {
			state = r.states.muted
		}
		if state.min > state.max || state.max > MaxVariableFrames {
			return false
		}
		var seen [MaxVariableFrames + 1]bool
		var peak time.Duration
		for _, f := range r.frames {
			if f.Muted != muted {
				continue
			}
			if f.Frames == 0 || f.Frames > MaxVariableFrames || seen[f.Frames] || f.Frames < state.min || f.Frames > state.max ||
				f.Count == 0 || f.Count > state.count || f.Over > f.Count || f.Over > state.over ||
				f.P99 < 0 || f.P99 > f.Peak || f.Peak > state.total ||
				(f.Peak > f.period()) != (f.Over > 0) || (f.P99 > f.period()) != (f.Over > f.Count/100) ||
				f.Count < 100 && f.P99 != f.Peak {
				return false
			}
			seen[f.Frames] = true
			state.count -= f.Count
			state.over -= f.Over
			state.total -= f.Peak
			peak = max(peak, f.Peak)
		}
		if state.count != 0 || state.over != 0 || peak != state.peak ||
			state.min != 0 && (!seen[state.min] || !seen[state.max]) {
			return false
		}
	}
	return true
}

func (r report) renderFrames(w io.Writer, name string) error {
	if len(r.frames) == 0 {
		return nil
	}
	fmt.Fprintf(w, "\nCallback load by observed size %s\n", name)
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "frames\tstate\tcallbacks\tload_p99_%\tload_max_%\tGo_over\tover_%")
	for _, f := range r.frames {
		state := "unmuted"
		if f.Muted {
			state = "muted"
		}
		scale := 100 / float64(f.period())
		fmt.Fprintf(t, "%d\t%s\t%d\t%.3f\t%.3f\t%d\t%.3f\n", f.Frames, state, f.Count,
			float64(f.P99)*scale, float64(f.Peak)*scale, f.Over, 100*float64(f.Over)/float64(f.Count))
	}
	return t.Flush()
}
