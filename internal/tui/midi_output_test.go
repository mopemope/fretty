package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/library"
)

func TestOutputPickupScene(t *testing.T) {
	for _, tc := range []struct {
		name             string
		cc, match, below byte
		max              int
	}{
		{"factory", 7, 74, 60, 12}, {"learned", 9, 51, 40, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p, s := showPanel(t)
			s.MIDIOutput.Pickup = true
			p.output = -18
			p.publishGains()
			showKeys(&p, tea.KeyF6, 's', 'a', tea.KeyEnter, tea.KeyEsc)
			if tc.cc != 7 {
				s.Show.Bindings = []library.Binding{{Action: "Output", CC: 9, Low: -30, High: 0}}
			}
			pedal := func(value byte) { applyPackMessage(&p, midiEvent{number: tc.cc, value: value}) }
			pedal(tc.match)
			pedal(126)
			if p.output < tc.max-1 || !p.muted {
				t.Fatal("pickup at exact match", p.output)
			}
			showKeys(&p, 'u', tea.KeyF7)
			if p.sceneIndex() != 1 || p.muted || p.output != -18 {
				t.Fatal("scene recall")
			}
			undo := len(p.edits.undo)
			pedal(127)
			if _, out := p.controls.GainTargets(); out != -18 || p.output != -18 || len(p.edits.undo) != undo {
				t.Fatalf("CC after recall changed output to %d dB", out)
			}
			if !strings.Contains(p.midiStatus(), "↓") {
				t.Fatal(p.midiStatus())
			}
			pedal(tc.below)
			if p.output >= -18 {
				t.Fatal("crossing failed")
			}
			pedal(127)
			if p.output != tc.max {
				t.Fatal("not tracking")
			}
			showKeys(&p, tea.KeyDown, tea.KeyLeft)
			if p.output != tc.max-1 {
				t.Fatal(p.output)
			}
			pedal(127)
			if p.output != tc.max-1 {
				t.Fatal("keyboard edit overridden")
			}
		})
	}
}

func TestOutputPickupRangeAndLimit(t *testing.T) {
	p, s := showPanel(t)
	s.MIDIOutput.MaxDB = new(-6)
	pedal := func(cc, v byte) { applyPackMessage(&p, midiEvent{number: cc, value: v}) }
	pedal(7, 127)
	if p.output != -6 {
		t.Fatal("factory cap", p.output)
	}
	s.Show.Bindings = []library.Binding{{Action: "Output", CC: 9, Low: -30, High: 0}}
	pedal(9, 0)
	if p.output != -30 {
		t.Fatal("direct mode")
	}
	pedal(9, 127)
	if p.output != -6 {
		t.Fatal("learned cap")
	}
	s.MIDIOutput.Pickup = true
	for _, out := range []int{-40, 0} {
		p.output = out
		p.publishGains()
		pedal(9, 0)
		pedal(9, 127)
		if p.output != out || !strings.Contains(p.midiStatus(), "range") {
			t.Fatal(p.output, p.midiStatus())
		}
	}
	pedal(11, 127)
	if p.input != 12 || !p.muted {
		t.Fatal("input or mute changed unexpectedly")
	}
}

func TestOutputPickupIgnoresHiddenMotion(t *testing.T) {
	p, s := showPanel(t)
	s.MIDIOutput.Pickup = true
	p.output = -18
	p.publishGains()
	pedal := func(value byte) { applyPackMessage(&p, midiEvent{number: 7, value: value}) }
	pedal(74)
	sendLibrary(&p, tea.KeyF6)
	pedal(126)
	sendLibrary(&p, tea.KeyEsc)
	pedal(127)
	if p.output != -18 {
		t.Fatal("picked up motion inside Show", p.output)
	}
}
