package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestStageUX(t *testing.T) {
	p := dirtyAmp(t)
	p.width, p.height = 120, 32
	p.saveNotice = strings.Repeat("x", 90)
	panelView(t, p, "CHANGES", "NO SIGNAL", "[6]", "01 AMP")
	p.held.Input = .9
	p.current.Input = .1
	panelView(t, p, "NOW -20.0", "· OK")
	commandKey(&p, 'k')
	showKeys(&p, []rune("chn")...)
	panelView(t, p, "Chain")
	sendLibrary(&p, tea.KeyEnter)
	if !p.stageMix.chain {
		t.Fatal("chain")
	}
	showKeys(&p, tea.KeyEsc)
	commandKey(&p, 'k')
	if !strings.Contains(p.commands()[0].label, "Chain") {
		t.Fatal("recent command")
	}
	showKeys(&p, []rune("delay feedback")...)
	panelView(t, p, "Feedback", "%")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyF12)
	for _, line := range strings.Split(ansi.Strip(p.View().Content), "\n") {
		if ansi.StringWidth(line) >= p.width {
			t.Fatal(line)
		}
	}
}
