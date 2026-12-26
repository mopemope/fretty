package dsp

import (
	"slices"
	"testing"
)

func TestMeterClickMatchesPractice(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	for _, meter := range []string{"4/4", "3/4", "6/8"} {
		m.SetClick(120, meter)
		if m.ClickBeat() != 0 {
			t.Fatal("stale beat", meter)
		}
		lead := PracticeLeadIn(120, 100, meter)
		n := 72000
		if meter == "4/4" {
			n = 96000
		}
		if len(lead) != n {
			t.Fatal(meter, len(lead))
		}
		out := make([]float32, n)
		for start := 0; start < n; start += 137 {
			block := out[start:min(n, start+137)]
			m.Process(block, block)
		}
		if !slices.Equal(out, lead) || m.ClickBeat() != MeterBeats(meter) {
			t.Fatal(meter, m.ClickBeat(), out[0], lead[0])
		}
		m.Process(out[:1], out[:1])
		if bar, beat := m.ClickPosition(); bar != 2 || beat != 1 {
			t.Fatal(meter, bar, beat)
		}
	}
	m.SetClick(120, "5/4")
	if m.ClickBeat() != 0 {
		t.Fatal("invalid grid")
	}
}
