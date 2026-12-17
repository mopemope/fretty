package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestLibraryNAMRole(t *testing.T) {
	p, s := testLibrary(t)
	s.Offline = true
	b := p.browser
	b.visible = true
	addTestIR(t, &p, 1)
	run := func(k rune) {
		t.Helper()
		cmd := sendLibrary(&p, k)
		if cmd == nil || !b.busy {
			t.Fatal("missing validation", p.View().Content)
		}
		m, _ := p.Update(cmd())
		p = m.(panel)
	}
	sendLibrary(&p, 'z')
	run('3')
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, tea.KeyDown) // Catalog cursor on IR, stage cursor on NAM.
	if b.entry().Kind != "ir" || !strings.Contains(p.View().Content, "n Role") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'n')
	if view := p.View().Content; !strings.Contains(view, "2 amp_cab") || !strings.Contains(view, "Esc") {
		t.Fatal(view)
	}
	run('2')
	role := func() string { return b.draft.Preset.Rig.Blocks[0].Role }
	if role() != "amp_cab" || !strings.Contains(p.View().Content, "Warn: amp_cab + cab IR") || !strings.Contains(p.View().Content, "default amp_cab") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyUp)
	sendLibrary(&p, tea.KeyEnter)
	if role() != "amp_cab" || !strings.Contains(p.View().Content, "Warn: amp_cab + cab IR") {
		t.Fatal("reselecting the NAM lost the warning", p.View().Content)
	}
	if err := library.SaveAs(s.Dir, "roles.json", b.draft.Preset); err != nil {
		t.Fatal(err)
	}
	q, err := config.LoadRig(filepath.Join(s.Dir, "roles.json"))
	if err != nil || !q.DoubleCab() {
		t.Fatal("lost double cab warning", err)
	}
	sendLibrary(&p, 'n')
	run('1')
	if role() != "amp_head" || b.draft.Preset.DoubleCab() {
		t.Fatal("false warning")
	}
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'n')
	run('2')
	sendLibrary(&p, 'n')
	sendLibrary(&p, tea.KeyEsc)
	if p.quitting || role() != "amp_cab" {
		t.Fatal("cancel changed role")
	}
	b.draft.Undo(true)
	if role() != "amp_head" {
		t.Fatal("lost redo")
	}
	sendLibrary(&p, 'n')
	run('0')
	if role() != "" {
		t.Fatal("clear role")
	}
}

func TestLibraryLiveNAMRole(t *testing.T) {
	p, s := livePanel(t, true)
	old := p.controls
	sendLibrary(&p, 'n')
	cmd := sendLibrary(&p, '2')
	if cmd == nil {
		t.Fatal("missing validation")
	}
	m, _ := p.Update(cmd())
	p = m.(panel)
	if p.muted || p.controls != old || p.currentPreset().Rig.Blocks[0].Role != "" || p.browser.draft.Preset.Rig.Blocks[0].Role != "amp_cab" {
		t.Fatal("editing affected live Rig")
	}
	cmd = sendLibrary(&p, 'v')
	if cmd == nil {
		t.Fatal("missing preview")
	}
	m, _ = p.Update(cmd())
	m, _ = m.Update(meterTick{})
	p = m.(panel)
	if s.Return == nil || s.Return.Preset.Rig.Blocks[0].Role != "" || p.currentPreset().Rig.Blocks[0].Role != "amp_cab" {
		t.Fatal("preview or backup")
	}
	cmd = sendLibrary(&p, 'n')
	if cmd == nil {
		t.Fatal("n no longer cancels preview")
	}
	m, _ = p.Update(cmd())
	m, _ = m.Update(meterTick{})
	p = m.(panel)
	if p.currentPreset().Rig.Blocks[0].Role != "" || s.Return != nil {
		t.Fatal("return failed")
	}
	sendLibrary(&p, 'g')
	sendLibrary(&p, 'n')
	sendLibrary(&p, 'm')
	if !p.muted || !p.controls.Muted() {
		t.Fatal("mute blocked")
	}
	if sendLibrary(&p, 'q') == nil || !p.quitting {
		t.Fatal("quit blocked")
	}
}
