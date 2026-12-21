package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func rigSlotPanel(t *testing.T) (panel, *library.Session, library.Entry) {
	t.Helper()
	p, s := testLibrary(t)
	q := library.Clone(p.browser.original)
	q.Name = "Lead"
	if err := library.SaveAs(s.Dir, "lead.json", q); err != nil {
		t.Fatal(err)
	}
	c, err := s.Catalog.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	s.ReplaceCatalog(c)
	p.browser.filter()
	for _, entry := range s.Entries {
		if entry.Kind == "rig" {
			return p, s, entry
		}
	}
	t.Fatal("missing Rig")
	return p, s, library.Entry{}
}

func TestRigSlotsAssignAndRecall(t *testing.T) {
	p, s, entry := rigSlotPanel(t)
	sendLibrary(&p, 'i')
	for p.browser.entry().Path != entry.Path {
		if p.browser.cursor >= len(p.browser.ids)-1 {
			t.Fatal("Rig missing from browser")
		}
		sendLibrary(&p, tea.KeyDown)
	}
	sendLibrary(&p, '?')
	sendLibrary(&p, '/')
	for _, r := range "F11" {
		sendLibrary(&p, r)
	}
	checkLibraryView(t, p, "F11 Rig slots")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyEsc)
	if cmd := sendLibrary(&p, tea.KeyF11); cmd != nil {
		t.Fatal("display started a worker")
	}
	checkLibraryView(t, p, "Assign to 1–3")
	sendLibrary(&p, '3')
	sendLibrary(&p, tea.KeyEnter)
	if got, status := s.ResolveRigSlot(2); got.Path != entry.Path || status != library.RigSlotReady {
		t.Fatal(got, status)
	}
	sendLibrary(&p, tea.KeyF11)
	sendLibrary(&p, '3')
	sendLibrary(&p, tea.KeyEnter)
	checkLibraryView(t, p, "Replace slot 3?")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyDelete)
	checkLibraryView(t, p, "Clear slot 3?")
	sendLibrary(&p, 'y')
	if _, status := s.ResolveRigSlot(2); status != library.RigSlotEmpty {
		t.Fatal(status)
	}

	if err := s.AssignRigSlot(2, entry); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'u')
	s.Evaluate = func(context.Context, config.Preset, *library.Ready) (*library.Fade, error) {
		t.Fatal("slot recall attempted a fade")
		return nil, nil
	}
	sendLibrary(&p, tea.KeyF11)
	checkLibraryView(t, p, "Lead", "Enter Recall and mute")
	sendLibrary(&p, tea.KeyEnter) // Slot 1 is empty.
	checkLibraryView(t, p, "Assign a Rig in Library")
	if p.controls.Muted() {
		t.Fatal("empty recall changed playback")
	}
	sendLibrary(&p, '3')
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil || !p.controls.Muted() {
		t.Fatal("valid recall did not mute and prepare")
	}
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyF11)
	m, _ := p.Update(cmd())
	if s.Next == nil || s.Next.Preset.RigPath != entry.Path || !s.Next.Mono.Muted() ||
		!m.(panel).quitting || s.Return != nil {
		t.Fatal("recall did not stage a muted switch")
	}
}

func TestRigSlotsRecallKeepsOldRig(t *testing.T) {
	for _, event := range []tea.Msg{
		tea.KeyPressMsg{Code: 'm'}, tea.KeyPressMsg{Code: tea.KeyEsc}, tea.BlurMsg{},
		tea.WindowSizeMsg{Width: 24, Height: 9}, tea.KeyPressMsg{Code: 'q'},
		tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, nil,
	} {
		t.Run(fmtSlotEvent(event), func(t *testing.T) {
			p, s, entry := rigSlotPanel(t)
			if err := s.AssignRigSlot(0, entry); err != nil {
				t.Fatal(err)
			}
			sendLibrary(&p, 'u')
			sendLibrary(&p, tea.KeyF11)
			cmd := sendLibrary(&p, tea.KeyEnter)
			if cmd == nil {
				t.Fatal(p.View().Content)
			}
			if event == nil {
				// Simulate a file change after the menu resolved its catalog entry.
				if err := os.WriteFile(entry.Path, []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			result := cmd()
			if event != nil {
				m, _ := p.Update(event)
				p = m.(panel)
				if _, lostFocus := event.(tea.BlurMsg); lostFocus {
					m, _ = p.Update(tea.FocusMsg{})
					p = m.(panel)
				}
			}
			m, _ := p.Update(result)
			got := m.(panel)
			if s.Next != nil || !got.controls.Muted() || got.browser.original.Name != "original" {
				t.Fatal(got.View().Content)
			}
			if event == nil {
				checkLibraryView(t, got, "Switch failed, kept previous Rig")
			}
		})
	}
}

func TestRigSlotPreparationFailure(t *testing.T) {
	p, s, entry := rigSlotPanel(t)
	if err := s.AssignRigSlot(0, entry); err != nil {
		t.Fatal(err)
	}
	s.PreparePlayback = func(context.Context, config.Preset) (*library.Ready, error) {
		return nil, errors.New("preparation failed")
	}
	old := p.controls
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyF11)
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil {
		t.Fatal(p.View().Content)
	}
	m, _ := p.Update(cmd())
	p = m.(panel)
	if s.Next != nil || p.controls != old || !p.controls.Muted() || p.browser.original.Name != "original" {
		t.Fatal(p.View().Content)
	}
	checkLibraryView(t, p, "Switch failed, kept previous Rig", "preparation failed")
}

func fmtSlotEvent(event tea.Msg) string {
	switch key := event.(type) {
	case tea.KeyPressMsg:
		return key.Keystroke()
	case tea.BlurMsg:
		return "blur"
	case tea.WindowSizeMsg:
		return "small"
	default:
		return "changed_on_disk"
	}
}

func TestRigSlotsOfflineAndBlocked(t *testing.T) {
	p, s, entry := rigSlotPanel(t)
	if err := s.AssignRigSlot(0, entry); err != nil {
		t.Fatal(err)
	}
	for _, block := range []func(*panel){
		func(p *panel) { p.help = true },
		func(p *panel) { p.browser.busy = true },
		func(p *panel) { p.browser.session.Return = &library.Ready{} },
		func(p *panel) { p.generation = 1 },
		func(p *panel) { p.blurred = true },
		func(p *panel) { p.height = 9 },
	} {
		copy := p
		block(&copy)
		sendLibrary(&copy, tea.KeyF11)
		if copy.rigSlots != nil {
			t.Fatal("opened over another mode")
		}
	}
	p.browser.busy, p.browser.session.Return = false, nil
	s.Offline, p.browser.visible = true, true
	s.PreparePlayback = func(context.Context, config.Preset) (*library.Ready, error) {
		return nil, errors.New("offline called playback preparation")
	}
	sendLibrary(&p, tea.KeyF11)
	cmd := sendLibrary(&p, 'r')
	if cmd == nil {
		t.Fatal(p.View().Content)
	}
	m, _ := p.Update(cmd())
	p = m.(panel)
	if p.browser.draft.Preset.Name != "Lead" || s.Next != nil || !p.controls.Muted() {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset.Name != "original" {
		t.Fatal("recall was not undoable")
	}
	if err := os.Remove(filepath.Join(s.Dir, "lead.json")); err != nil {
		t.Fatal(err)
	}
	c, err := s.Catalog.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	p.browser.finishRescan(rescanResult{catalog: c})
	sendLibrary(&p, tea.KeyF11)
	checkLibraryView(t, p, "Missing")
	if cmd := sendLibrary(&p, 'r'); cmd != nil || !strings.Contains(p.View().Content, "reassign") {
		t.Fatal(p.View().Content)
	}
}

func TestRegressionSlotRecallKeepsAmpEdits(t *testing.T) {
	for _, quick := range []bool{false, true} {
		p, s, entry := rigSlotPanel(t)
		if err := s.AssignRigSlot(0, entry); err != nil {
			t.Fatal(err)
		}
		sendLibrary(&p, tea.KeyRight)
		checkUnsaved(t, p, true)
		if quick {
			sendLibrary(&p, tea.KeyF12)
		}
		recall := func() tea.Cmd {
			if quick {
				return sendLibrary(&p, tea.KeyF2)
			}
			sendLibrary(&p, tea.KeyF11)
			return sendLibrary(&p, tea.KeyEnter)
		}
		if cmd := recall(); cmd != nil || p.confirm == nil || s.Next != nil {
			t.Fatalf("quick=%v started a switch without confirmation", quick)
		}
		sendLibrary(&p, tea.KeyEsc)
		checkUnsaved(t, p, true)
		if cmd := recall(); cmd != nil || p.confirm == nil {
			t.Fatal("missing second confirmation")
		}
		if cmd := sendLibrary(&p, 'd'); cmd == nil {
			t.Fatal("explicit discard did not start the switch")
		}
	}
}
