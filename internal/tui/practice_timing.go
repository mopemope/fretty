package tui

import (
	"fmt"
	"math"

	"github.com/mopemope/fretty/internal/practice"
)

type takeTiming struct {
	rows  [practice.TakeCount]practice.Timing
	hit   int
	retry bool
}

func (m *practicePanel) analyzeTiming() {
	if m.divisions == 0 {
		m.divisions = 1
	}
	v := m.takes
	v.timing = &takeTiming{rows: v.audio.Timing(m.latencyMS, m.divisions)}
	v.selectLargestOffset()
}

func (v *practiceTakes) selectLargestOffset() {
	t := v.timing
	t.hit = 0
	hits := t.rows[v.index].Hits
	for i, h := range hits {
		if math.Abs(h.Offset) > math.Abs(hits[t.hit].Offset) {
			t.hit = i
		}
	}
}

// Keep source beats anchored to A. Include one beat of lead-in where
// possible and never move either marker outside the recorded region.
func (m *practicePanel) retryRange() (int, int) {
	v, s := m.takes, m.settings
	target := v.timing.rows[v.index].Hits[v.timing.hit].Frame
	beat := float64(60*practice.Rate) / float64(s.BPM)
	n := max(0, math.Floor(float64(target-s.A)/beat+.0001)-1)
	a := s.A + int(math.Round(n*beat))
	b := min(s.B, s.A+int(math.Round((n+2)*beat)))
	return min(a, b-practice.MinLoop), b
}

func (m *practicePanel) timingKey(key string) {
	v := m.takes
	t := v.timing
	if t.retry {
		t.retry = false
		if key == "y" {
			a, b := m.retryRange()
			if a != m.settings.A || b != m.settings.B {
				m.rememberEdit("retry")
			}
			m.settings.A, m.settings.B, m.frame = a, b, a
			m.takes = nil
			m.hint = "Retry ready · u then Space"
		}
		return
	}
	switch key {
	case "t", "esc", "q", "ctrl+p":
		v.timing = nil
	case "1", "2", "3":
		if i := int(key[0] - '1'); i < v.audio.Count() {
			v.index = i
			v.selectLargestOffset()
		}
	case "left":
		t.hit = max(0, t.hit-1)
	case "right":
		if t.hit+1 < len(t.rows[v.index].Hits) {
			t.hit++
		}
	case "g":
		m.divisions *= 2
		if m.divisions > 4 {
			m.divisions = 1
		}
		m.analyzeTiming()
	case "[", "]", "{", "}", "shift+[", "shift+]":
		step := 1
		if key != "[" && key != "]" {
			step = 10
		}
		if key == "[" || key == "{" || key == "shift+[" {
			step = -step
		}
		m.latencyMS = max(0, min(practice.MaxLatencyMS, m.latencyMS+step))
		m.analyzeTiming()
	case "r":
		t.retry = len(t.rows[v.index].Hits) > 0
	}
}

func (m *practicePanel) timingLines(state string) []string {
	v := m.takes
	t := v.timing
	lines := []string{
		fmt.Sprintf("%s · Timing · %.1f BPM", state, float64(m.settings.BPM*m.settings.Speed)/100),
		fmt.Sprintf("g Grid 1/%d   [ ] RTT %d ms", 4*m.divisions, m.latencyMS),
		"Take   Picks    Mean ms    SD ms",
	}
	for i := range v.audio.Count() {
		r := t.rows[i]
		mark := " "
		if i == v.index {
			mark = "›"
		}
		line := fmt.Sprintf("%s %d    %5d", mark, i+1, len(r.Hits))
		if len(r.Hits) > 0 {
			line += fmt.Sprintf("    %+7.1f", r.Mean)
		}
		if len(r.Hits) > 1 {
			line += fmt.Sprintf("   %6.1f", r.Spread)
		}
		lines = append(lines, line)
	}
	if t.retry {
		a, b := m.retryRange()
		return append(lines, "Retry "+frameTime(a)+" – "+frameTime(b), "Discard unsaved takes? y / n")
	}
	hits := t.rows[v.index].Hits
	detail := "No picks detected"
	if len(hits) > 0 {
		h := hits[t.hit]
		detail = fmt.Sprintf("#%d  %s  %+.1f ms", t.hit+1, frameTime(h.Frame), h.Offset)
	}
	return append(lines, detail, "− Early / + Late   A = beat 1", "1–3 Take   ←→ Pick   r Retry", "Shift+[ ] ±10 ms   Esc Back")
}
