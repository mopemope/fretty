package tui

import (
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

func tonePanel(t *testing.T) (panel, *library.Session) {
	t.Helper()
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p, s := testLibrary(t)
	a := toneplan.Search(s.Catalog, toneplan.Query{}).Assets[0].Ref
	a.Role = "amp_cab"
	one := toneplan.PlanSpec{Version: 1, Amp: a}
	two := one
	two.Treble = -2
	r := toneplan.Evaluate(s.Catalog, []toneplan.PlanSpec{one, two}, true)
	if r.Code != "ok" || r.Batch == "" {
		t.Fatal(r)
	}
	c, err := s.Rescan()
	if err != nil || len(c.Entries) != 1 || c.Entries[0].Path != s.Entries[0].Path {
		t.Fatal(c, err)
	}
	sendLibrary(&p, 'i')
	return p, s
}
func finishTone(t *testing.T, p *panel, k rune) {
	t.Helper()
	cmd := sendLibrary(p, k)
	if cmd == nil {
		t.Fatal(k, p.browser.status)
	}
	m, _ := p.Update(cmd())
	*p = m.(panel)
}
func TestTonePreviewReturnSave(t *testing.T) {
	p, s := tonePanel(t)
	orig := p.browser.draft.Preset
	finishTone(t, &p, tea.KeyF4)
	if p.browser.paths == nil || p.browser.draft.Preset != orig {
		t.Fatal(p.browser.status)
	}
	finishTone(t, &p, '2')
	if !p.muted || s.Next != nil || p.browser.draft.Preset.Rig.Master.Treble != -2 {
		t.Fatal(p.browser.status)
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset != orig {
		t.Fatal("not one undo")
	}
	finishTone(t, &p, tea.KeyF4)
	finishTone(t, &p, '2')
	finishTone(t, &p, 'v')
	if s.Next == nil || s.Return == nil || s.Next.Preset.Rig.Master.Treble != -2 {
		t.Fatal(p.browser.status)
	}
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'n')
	if !p.muted || s.Next.Preset.Name != orig.Name || s.Next.Preset.Rig.Master.Treble != 0 {
		t.Fatal("return")
	}
	p = sessionPanel(s.Next, s)
	sendLibrary(&p, 'i')
	finishTone(t, &p, tea.KeyF4)
	finishTone(t, &p, '2')
	for _, k := range "smetal" {
		sendLibrary(&p, k)
	}
	finishTone(t, &p, tea.KeyEnter)
	saved, err := config.LoadRig(filepath.Join(s.Dir, "metal.json"))
	if err != nil || saved.Rig.Master.Treble != -2 || saved.OutputDB != orig.OutputDB {
		t.Fatal(err, p.browser.status)
	}
	if library.SaveAs(s.Dir, "metal.json", orig) == nil {
		t.Fatal("overwrote")
	}
}
func TestToneCancelAndDrift(t *testing.T) {
	p, s := tonePanel(t)
	s.Offline = true
	orig := p.browser.draft.Preset
	finishTone(t, &p, tea.KeyF4)
	cmd := sendLibrary(&p, '2')
	sendLibrary(&p, tea.KeyEsc)
	next := sendLibrary(&p, tea.KeyF4)
	m, _ := p.Update(cmd())
	p = m.(panel)
	if !p.browser.busy || p.browser.draft.Preset != orig {
		t.Fatal("stale")
	}
	m, _ = p.Update(next())
	p = m.(panel)
	if err := os.WriteFile(s.Entries[0].Path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	finishTone(t, &p, '2')
	if p.browser.draft.Preset != orig || p.browser.status == "" {
		t.Fatal("asset drift")
	}
}

func TestTonePreservesMIDIAndControls(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	p, s := testLibrary(t)
	for _, name := range []string{"a.json", "z.json"} {
		if err := library.SaveAs(s.Dir, name, p.browser.draft.Preset); err != nil {
			t.Fatal(err)
		}
	}
	before, err := s.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	p.controls.SetBypass(true)
	p.input, p.output = -3, -8
	p.controls.SetGains(p.input, p.output)
	sendLibrary(&p, 'i')
	original := p.currentPreset()
	a := toneplan.Search(before, toneplan.Query{}).Assets[0].Ref
	a.Role = "amp_cab"
	r := toneplan.Evaluate(before, []toneplan.PlanSpec{{Version: 1, Amp: a, Bass: -2}}, true)
	if r.Code != "ok" {
		t.Fatal(r)
	}
	finishTone(t, &p, tea.KeyF4)
	finishTone(t, &p, '1')
	if !p.controls.Muted() || !p.controls.Bypassed() || p.input != -3 || p.output != -8 || s.Next != nil || p.browser.draft.Preset.InputDB != -3 || p.browser.draft.Preset.OutputDB != -8 || p.currentPreset().Rig.Master != original.Rig.Master {
		t.Fatal("changed live controls")
	}
	after, err := s.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	if len(before.Entries) != len(after.Entries) {
		t.Fatal("library changed")
	}
	for i := range 2 {
		e := midiEvent{program: true, number: byte(i)}
		x, y := midiRig(before.Entries, "", e), midiRig(after.Entries, "", e)
		if x == nil || y == nil || x.Path != y.Path || x.Hash != y.Hash {
			t.Fatal("MIDI order or Rig changed")
		}
	}
}
func TestToneMissingAsset(t *testing.T) {
	p, s := tonePanel(t)
	original := p.browser.draft.Preset
	finishTone(t, &p, tea.KeyF4)
	if err := os.Remove(s.Entries[0].Path); err != nil {
		t.Fatal(err)
	}
	finishTone(t, &p, '1')
	if p.browser.draft.Preset != original || p.browser.status == "" || s.Next != nil {
		t.Fatal("missing asset accepted")
	}
}

func TestToneReplaceDirty(t *testing.T) {
	p, _ := tonePanel(t)
	sendLibrary(&p, 'd')
	dirty := p.browser.draft.Preset
	finishTone(t, &p, tea.KeyF4)
	for _, cancel := range []rune{'n', tea.KeyEsc} {
		if sendLibrary(&p, '2') != nil || p.browser.paths.proposal.confirm != 2 {
			t.Fatal("no confirmation")
		}
		sendLibrary(&p, cancel)
		if p.browser.draft.Preset != dirty || p.browser.paths == nil {
			t.Fatal("cancel")
		}
	}
	sendLibrary(&p, '2')
	finishTone(t, &p, 'y')
	if p.browser.draft.Preset.Rig.Master.Treble != -2 {
		t.Fatal("not applied")
	}
	sendLibrary(&p, 'u')
	if p.browser.draft.Preset != dirty {
		t.Fatal("undo")
	}
}
