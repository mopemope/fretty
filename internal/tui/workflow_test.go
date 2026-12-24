package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
)

func TestNumericWorkflow(t *testing.T) {
	p := dirtyAmp(t)
	coarse := tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModShift}
	before := p.input
	applyPackMessage(&p, coarse)
	if p.input != before+5 {
		t.Fatal(p.input)
	}
	commandKey(&p, 'z')
	if p.input != before {
		t.Fatal("grouped adjustment")
	}
	showKeys(&p, 'u')
	applyPackMessage(&p, coarse)
	if p.input != before || p.muted {
		t.Fatal("live coarse edit")
	}
	showKeys(&p, '=', 'q', 'u', '1', tea.KeyEnter)
	if p.quitting || p.number == nil || p.number.text != "" {
		t.Fatal("typing leaked")
	}
	showKeys(&p, 'm', '9', '9', '9', tea.KeyEnter)
	if p.input != before || p.number == nil {
		t.Fatal("out of range")
	}
	showKeys(&p, tea.KeyEsc, '=', '-', '3', tea.KeyEnter)
	if p.input != -3 || !p.muted {
		t.Fatal("entry")
	}
	showKeys(&p, tea.KeyF5, tea.KeyDown, tea.KeyDown, tea.KeyDown, '=', '2', '5', '.', '5', tea.KeyEnter)
	if p.controls.Settings().FX.Delay.Feedback != .255 {
		t.Fatal(p.controls.Settings().FX)
	}
	applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyRight, Mod: tea.ModCtrl})
	if p.controls.Settings().FX.Delay.Feedback != .256 {
		t.Fatal("fine")
	}
	sendLibrary(&p, '=')
	applyPackMessage(&p, tea.BlurMsg{})
	if p.number != nil || p.inputNotice == "" {
		t.Fatal("focus")
	}
}

func TestToneUsageWorkflow(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	a, b := namChoice{"private_a.nam", "a"}, namChoice{"private_b.nam", "b"}
	var port AmpPort
	h := &port.tones
	h.restore()
	c := &chooser{history: h, entries: []searchableNAM{{a, "lead"}, {b, "lead b"}}, selected: b, scanned: true, query: "lead"}
	c.changeOrder("f")
	c.changeOrder("s")
	if c.matches != 1 || c.visible[0] != b {
		t.Fatal("favorite")
	}
	c.rememberTone()
	if h.selected != b || h.query != "lead" {
		t.Fatal(h)
	}
	h.pending = a
	port.RestoreAmpEdits()
	p := ampPanel("")
	p.attachAmp(&port)
	if len(h.Recent) != 0 {
		t.Fatal("failed load counted")
	}
	h.used(a)
	h.used(a)
	h.used(b)
	c.changeOrder("s")
	if c.visible[0] != b || c.matches != 2 {
		t.Fatal("recent")
	}
	c.changeOrder("s")
	if c.visible[0] != a || !h.save() {
		t.Fatal("frequent")
	}
	var restored toneHistory
	restored.restore()
	if !restored.Favorites[b.identity()] || restored.Usage[a.identity()] != 2 {
		t.Fatal(restored)
	}
	data, err := os.ReadFile(filepath.Join(dir, "fretty", "tone-usage.json"))
	if err != nil || strings.Contains(string(data), "private") {
		t.Fatal("raw path saved", err)
	}
}
func TestStatusExpiry(t *testing.T) {
	p := ampPanel("")
	p.successNotice("Saved Rig")
	p.noticeDeadline = time.Now().Add(-time.Second)
	applyPackMessage(&p, meterTick{})
	if p.saveNotice != "" {
		t.Fatal("stale notice")
	}
	p.successNotice("Loaded NAM")
	p.failureNotice("Load failed")
	p.noticeDeadline = time.Now().Add(-time.Second)
	applyPackMessage(&p, meterTick{})
	if !strings.Contains(p.noticeRow(), "× Load failed") {
		t.Fatal(p.saveNotice)
	}
}
