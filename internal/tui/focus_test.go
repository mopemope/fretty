package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestControlFocus(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	for _, step := range []struct {
		key            rune
		target, marker string
	}{
		{0, "←→ INPUT", "› INPUT"},
		{tea.KeyDown, "←→ OUTPUT", "› OUTPUT"},
		{'2', "←→ BASS", "› 2 BASS"},
		{'x', "←→ 1 Pedal · IN", "› Pedal"},
		{tea.KeyDown, "←→ 2 Amp · IN", "› Amp"},
		{tea.KeyTab, "←→ 2 Amp · OUT", "› OUT"},
		{tea.KeyEsc, "←→ OUTPUT", "› OUTPUT"},
		{tea.KeyEnter, "↑↓ 1 Pedal · IN", "› ON"},
		{tea.KeyRight, "↑↓ 2 Amp · IN", "› 2 AMP"},
		{tea.KeyTab, "↑↓ 2 Amp · OUT", "› OUT"},
	} {
		if step.key != 0 {
			sendLibrary(&p, step.key)
		}
		view := ansi.Strip(panelView(t, p))
		checkFrame(t, p, view)
		if !strings.Contains(view, "KEYS   "+step.target) || !strings.Contains(view, step.marker) {
			t.Fatalf("expected %s and %s\n%s", step.target, step.marker, view)
		}
		gain := !p.stageMix.active && p.knob == 0
		if strings.Contains(view, "› LEVELS") != gain || p.knob == 2 && strings.Count(view, "┃") != 10 {
			t.Fatal(view)
		}
	}
}

func TestCompactControlFocus(t *testing.T) {
	p := newDemo()
	p.held.Input = 1
	for _, key := range []rune{'4', 'x', tea.KeyTab, tea.KeyTab, tea.KeyEsc, tea.KeyEnter, tea.KeyRight} {
		sendLibrary(&p, key)
		for _, p.width = range []int{38, 46, 55, 56, 71, 80} {
			for _, p.height = range []int{10, 12, 18, 24, 32} {
				view := ansi.Strip(panelView(t, p, "CLIP", "Muted", "q Quit"))
				if p.stageMix.active {
					value := "[+0 dB]"
					if p.stageMix.field == 2 {
						value = "100%]"
					}
					if !strings.Contains(view, value) {
						t.Fatal(view)
					}
				}
				if p.knob == 4 && !strings.Contains(view, "› 4 TREBLE") {
					t.Fatal(view)
				}
				for _, line := range strings.Split(view, "\n") {
					if ansi.StringWidth(line) >= p.width {
						t.Fatal(view)
					}
				}
			}
		}
	}
}

func TestFocusBlockIndex(t *testing.T) {
	p := ampPanel("")
	p.amp.Blocks = []dsp.Block{{Kind: "gain"}, {Kind: "ir", Role: "cab"}}
	p.stageMix = stageMixFocus{active: true, field: 2}
	if got := p.keysHeading(); got != "KEYS   ←→ 2 Cab · MIX" {
		t.Fatal(got)
	}
}

func TestCompactChainBlockIndex(t *testing.T) {
	p := ampPanel("")
	p.amp.Blocks = []dsp.Block{
		{Kind: "nam", Role: "pedal", File: "drive.nam"},
		{Kind: "gain"},
		{Kind: "ir", Role: "cab", File: "cab.wav"},
	}
	p.stageMix = stageMixFocus{active: true, chain: true, row: 1}
	rack := ansi.Strip(strings.Join(p.pedalRack(36, 4), "\n"))
	if !strings.Contains(rack, "› 3 ON  cab.wav") || p.keysHeading() != "KEYS   ↑↓ 3 Cab · IN" {
		t.Fatal(rack, p.keysHeading())
	}
}
