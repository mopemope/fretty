package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestChorusWidthEditor(t *testing.T) {
	p := newDemo()
	p.width, p.height = 100, 28
	showKeys(&p, tea.KeyF5, tea.KeyF5, tea.KeyF5, 'f', tea.KeyRight, '2', tea.KeyEnter)
	if p.demoFX.Chorus.Width != 100 {
		t.Fatal("Wide Chorus", p.demoFX)
	}
	showKeys(&p, 'a', tea.KeyUp, '=', '3', '5', tea.KeyEnter)
	panelView(t, p, "Width  35%")
	showKeys(&p, 'w')
	panelView(t, p, "Width 35%")
	showKeys(&p, 'w')
	panelView(t, p, "Width", "100% → 35%")
	showKeys(&p, tea.KeyEsc, '0')
	if p.demoFX.Chorus.Width != 0 {
		t.Fatal("reset", p.demoFX)
	}
	sendHistoryKey(&p, 'z')
	if p.demoFX.Chorus.Width != 35 {
		t.Fatal("undo", p.demoFX)
	}
}
