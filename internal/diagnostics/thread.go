package diagnostics

import (
	"fmt"
	"time"
)

type peakThread struct {
	cpu      time.Duration
	policy   string
	priority int32
}

func (p *peakThread) UnmarshalJSON(data []byte) error {
	if object(data, map[string]any{"cpu_ns": &p.cpu, "policy": &p.policy, "priority": &p.priority}) != nil || p.cpu < 0 {
		return invalid
	}
	switch p.policy {
	case "other", "batch":
		if p.priority < -20 || p.priority > 19 {
			return invalid
		}
	case "rr", "fifo":
		if p.priority < 1 || p.priority > 99 {
			return invalid
		}
	case "deadline", "idle", "unknown":
		if p.priority != 0 {
			return invalid
		}
	default:
		return invalid
	}
	return nil
}

type threadLoad struct {
	samples, half, low uint64
	peak               peakThread
}

func (l *threadLoad) UnmarshalJSON(data []byte) error {
	if object(data, map[string]any{
		"samples": &l.samples, "over_half_budget": &l.half,
		"low_cpu_over_budget": &l.low, "at_go_max": &l.peak,
	}, "at_go_max") != nil || l.samples == 0 || l.low > l.half || l.half > l.samples {
		return invalid
	}
	return nil
}

func (l threadLoad) valid(count, over uint64, peak time.Duration) bool {
	// Overruns without a clock reading are absent from both CPU counters.
	return l.samples <= count && l.low <= over && over <= count-l.samples+l.half &&
		l.peak.cpu <= peak && (l.peak.policy != "" || l.samples < count || peak == 0)
}

const threadColumns = "CPU_samples\tover_half\tlow_CPU_over\tCPU_at_max_ms\toff_CPU_at_max_ms\tscheduler"

func (l threadLoad) columns(peak time.Duration) string {
	if l.samples == 0 {
		return "—\t—\t—\t—\t—\t—"
	}
	stats := fmt.Sprintf("%d\t%d\t%d", l.samples, l.half, l.low)
	p := l.peak
	if p.policy == "" {
		return stats + "\t—\t—\t—"
	}
	policy := p.policy
	switch policy {
	case "rr", "fifo":
		policy += fmt.Sprintf("/rt=%d", p.priority)
	case "other", "batch":
		policy += fmt.Sprintf("/nice=%d", p.priority)
	case "unknown":
		policy = "—"
	}
	return fmt.Sprintf("%s\t%s\t%s\t%s", stats, ms(p.cpu), ms(peak-p.cpu), policy)
}
