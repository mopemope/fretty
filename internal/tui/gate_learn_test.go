package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestGateLearnModal(t *testing.T) {
	p, _ := practiceScreen(t)
	m, err := p.rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	p.controls = &m.Controls
	before := p.ampState()
	sendLibrary(&p, 'u')
	sendHistoryKey(&p, 'l')
	panelView(t, p, "GATE LEARN", "Damp all strings")
	showKeys(&p, 'u', 'v', 'k')
	if !p.muted || !m.Muted() || p.clicking || p.take.Busy() {
		t.Fatal("modal bypassed")
	}
	measure := func() {
		for _, level := range []float32{.0002, .01} {
			sendLibrary(&p, tea.KeyEnter)
			x := make([]float32, 96000)
			for i := range x {
				x[i] = level
			}
			m.Process(x, x)
		}
	}
	measure()
	panelView(t, p, "Enter Enable Gate")
	if p.ampState() != before {
		t.Fatal("auto applied")
	}
	sendLibrary(&p, tea.KeyEnter)
	if !p.muted || p.gateLearn != nil || !m.Settings().Gate.Enabled || m.Settings().Gate == before.edit.Gate {
		t.Fatal(m.Settings().Gate)
	}
	panelView(t, p, "Ctrl+Z Undo")
	sendHistoryKey(&p, 'l')
	measure()
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "Gate already set")
	if len(p.edits.undo) != 1 {
		t.Fatal("reapplying the same threshold changed history")
	}
	sendHistoryKey(&p, 'z')
	if p.ampState() != before {
		t.Fatal("undo")
	}
	sendHistoryKey(&p, 'l')
	g := p.gateLearn
	sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, tea.BlurMsg{})
	if g == nil || g.Valid(p.controls) || p.gateLearn != nil || !p.muted {
		t.Fatal("blur")
	}
}

func TestGateLearnQuitPreservesEdits(t *testing.T) {
	p := dirtyAmp(t)
	p.practice = &practicePanel{}
	before := p.ampState()
	sendHistoryKey(&p, 'l')
	panelView(t, p, "GATE LEARN")
	g := p.gateLearn
	sendLibrary(&p, tea.KeyEnter)
	if cmd := sendLibrary(&p, 'q'); cmd != nil || p.quitting || p.gateLearn != nil || g.Valid(p.controls) {
		t.Fatal("quit skipped confirmation or kept measuring")
	}
	panelView(t, p, "Unsaved changes", "Quit?")
	sendLibrary(&p, tea.KeyEsc)
	if !p.muted || p.ampState() != before || !p.ampUnsaved() {
		t.Fatal("cancel lost edits or unmuted")
	}
}

func TestGateLearnBypassNotice(t *testing.T) {
	p, _ := practiceScreen(t)
	p.controls.SetBypass(true)
	sendHistoryKey(&p, 'l')
	panelView(t, p, "Turn off bypass")
	if p.gateLearn != nil {
		t.Fatal("started in bypass")
	}
}

func TestGateHoldTip(t *testing.T) {
	p, _ := practiceScreen(t)
	p.width, p.height = 38, 10
	p.goPage(2)
	p.field = 2
	showKeys(&p, '=', '1', tea.KeyEnter)
	panelView(t, p, "Hold  1 ms", "Try Hold 3–5 ms")
	showKeys(&p, '=', '5', tea.KeyEnter)
	panelView(t, p, "Hold  5 ms")
	if _, _, tip, _ := p.renderEdit(36); tip != "" {
		t.Fatal(tip)
	}
}
