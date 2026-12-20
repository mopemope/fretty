package tui

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
)

func TestLibraryOfflineDiscard(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline, p.browser.visible = true, true
	sendLibrary(&p, 'd')
	if !strings.Contains(p.View().Content, "Unsaved draft") {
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

func TestRegressionLibraryQuitKeepsAmpEdits(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, tea.KeyRight)
	checkUnsaved(t, p, true)
	sendLibrary(&p, 'i')
	if cmd := sendLibrary(&p, 'q'); cmd != nil || p.confirm == nil || p.quitting {
		t.Fatal("Library quit discarded the Amp edit without confirmation")
	}
	sendLibrary(&p, tea.KeyEsc)
	if !p.ampUnsaved() {
		t.Fatal("cancel lost the Amp edit")
	}
	if !p.browser.visible || p.quitting {
		t.Fatal("cancel did not return to Library")
	}
}

func TestRegressionLibraryQuitWithBothEdits(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'd')
	if !p.browser.unsaved() {
		t.Fatal("expected a distinct Library draft edit")
	}
	if cmd := sendLibrary(&p, 'q'); cmd != nil || p.browser.exitAction != "quit" {
		t.Fatal("missing Library confirmation")
	}
	if cmd := sendLibrary(&p, 'y'); cmd != nil || p.confirm == nil || p.quitting {
		t.Fatal("discarding the Library draft also discarded Amp edits")
	}
	sendLibrary(&p, tea.KeyEsc)
	if !p.ampUnsaved() || !p.browser.visible || p.browser.unsaved() || p.quitting {
		t.Fatal("cancel did not preserve Amp edits and discard only the Library draft")
	}
}

func TestRegressionLibraryQuitSavesAmpEdit(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'q')
	sendLibrary(&p, 's')
	applyPackMessage(&p, tea.PasteMsg{Content: "amp-edit"})
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil || p.quitting {
		t.Fatal("must save before quitting")
	}
	m, quit := p.Update(cmd())
	if quit == nil || !m.(panel).quitting {
		t.Fatal("successful save did not quit")
	}
	q, err := config.LoadRig(filepath.Join(s.Dir, "amp-edit.json"))
	if err != nil || q.InputDB != 1 {
		t.Fatal(q.InputDB, err)
	}
}

func TestRegressionLibraryQuitInterruptsPreparation(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, 'i')
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	p.browser.busy, p.browser.switching, p.browser.cancel = true, true, cancel
	p.browser.request.Action = "Apply"
	if cmd := sendLibrary(&p, 'q'); cmd != nil || p.confirm == nil || ctx.Err() != context.Canceled {
		t.Fatal("quit confirmation left switch preparation running")
	}
}
