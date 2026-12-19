package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestAmpLights(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	for i, label := range knobNames {
		p.knob = i + 1
		rows := p.knobStrip(68, true)
		if !strings.Contains(ansi.Strip(rows[0]), "› "+string(rune('1'+i))+" "+label) {
			t.Fatal(rows[0])
		}
		for _, row := range rows {
			if ansi.StringWidth(row) != 68 {
				t.Fatal(row)
			}
		}
	}
	p.knob = 0
	p.demoKnobs.enabled = false
	p.demoStages[0].Bypass = true
	view := ansi.Strip(panelView(t, p, "○ OFF", "● ON", "Muted", "OFF -52 dB"))
	checkFrame(t, p, view)
	if !strings.Contains(view, "╱╱╱╱╱╱") {
		t.Fatal(view)
	}
	for w := 36; w <= 68; w++ {
		header, footer, _, _ := p.playingFrame(w, "■  Muted")
		if ansi.StringWidth(header) != w || !strings.Contains(ansi.Strip(header), "■  Muted") || !strings.Contains(header+footer, "u Unmute") {
			t.Fatal(w, header)
		}
	}
}
