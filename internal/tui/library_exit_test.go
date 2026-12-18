package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestLibraryOfflineDiscard(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline, p.browser.visible = true, true
	sendLibrary(&p, 'd')
	if !strings.Contains(p.View().Content, "Draft · Unsaved") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	if p.quitting || !strings.Contains(p.View().Content, "Discard") {
		t.Fatal(p.View().Content)
	}
	m, cmd := p.Update(tea.KeyPressMsg{Code: 'y', IsRepeat: true})
	if cmd != nil || m.(panel).quitting {
		t.Fatal("repeat confirmed discard")
	}
	sendLibrary(&p, tea.KeyEsc)
	if !p.browser.unsaved() || p.browser.exitAction != "" {
		t.Fatal("cancel lost edits")
	}
	sendLibrary(&p, 'u')
	if p.browser.unsaved() || sendLibrary(&p, 'q') == nil || !p.quitting {
		t.Fatal("undo to initial rig should exit immediately")
	}
}

func TestLibraryLiveDiscard(t *testing.T) {
	p, _ := livePanel(t, true)
	sendLibrary(&p, 'd')
	sendLibrary(&p, 'i')
	if !p.muted || !p.controls.Muted() || !strings.Contains(p.View().Content, "Close library") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'n')
	if !p.muted || !p.browser.visible || !p.browser.unsaved() {
		t.Fatal("cancel must stay muted with edits")
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, 'y')
	if p.browser.visible || p.quitting || !p.muted {
		t.Fatal("return to performance")
	}
	sendLibrary(&p, 'i')
	if p.browser.unsaved() || len(p.browser.draft.Preset.Rig.Blocks) != 1 {
		t.Fatal("draft survived discard")
	}
	sendLibrary(&p, 'd')
	sendLibrary(&p, 'q')
	m, cmd := p.Update(tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if cmd == nil || !m.(panel).quitting || !m.(panel).muted {
		t.Fatal("blocked emergency quit")
	}
}

func TestLibrarySaveFailureKeepsDirty(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline, p.browser.visible = true, true
	for range 2 {
		sendLibrary(&p, 'd')
		for _, k := range "ssaved.toml" {
			sendLibrary(&p, k)
		}
		cmd := sendLibrary(&p, tea.KeyEnter)
		if cmd == nil {
			t.Fatal(p.View().Content)
		}
		m, _ := p.Update(cmd())
		p = m.(panel)
	}
	if !p.browser.unsaved() || sendLibrary(&p, 'q') != nil || p.quitting {
		t.Fatal(p.View().Content)
	}
}
