package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

func TestSimilarLibrary(t *testing.T) {
	p, s := testLibrary(t)
	raw, err := os.ReadFile(s.Entries[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"twin", "unique", "copy"} {
		data := raw
		if i != 2 {
			data = []byte(string(raw) + strings.Repeat(" ", i+1))
		}
		if err := os.WriteFile(filepath.Join(s.Dir, name+".nam"), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "twin-duplicate.nam"), append(raw, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := s.Catalog.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	s.ReplaceCatalog(c)
	if err := os.Remove(filepath.Join(s.Dir, "twin-duplicate.nam")); err != nil {
		t.Fatal(err)
	}
	b := p.browser
	b.filter()
	sendLibrary(&p, 'i')
	original := b.entry()
	cmd := sendLibrary(&p, tea.KeyF9)
	if cmd == nil {
		t.Fatal(p.View().Content)
	}
	for cmd != nil {
		cmd = applyPackMessage(&p, cmd())
	}
	v := b.similar
	if v == nil || v.next != 3 || len(v.matches) != 2 || !strings.Contains(p.View().Content, "Palm") {
		t.Fatal(v, p.View().Content)
	}
	peak := v.reference.TruePeak
	v.reference.TruePeak = 1
	if !strings.Contains(p.View().Content, "CLIP") {
		t.Fatal("missing intersample warning")
	}
	v.reference.TruePeak = peak
	for _, x := range v.matches {
		e := s.Entries[b.ids[x.row]]
		if e.Name == "twin-duplicate.nam" || e.Name != x.match.Asset.Name {
			t.Fatalf("selected stale copy %q for %q", e.Name, x.match.Asset.Name)
		}
	}
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyDown)
	if v.goal != 1 || v.selected != 1 || v.matches[0].match.Distance == 0 {
		t.Fatal(v)
	}
	target := v.matches[1].match.Asset.SHA
	sendLibrary(&p, tea.KeyEnter)
	if b.similar != nil || b.entry().Hash != target || target == original.Hash || !p.muted || b.draft.Preset.Rig.Blocks[0].File != filepath.Join(s.Dir, "sample.nam") {
		t.Fatal(p.View().Content)
	}
	stale := sendLibrary(&p, tea.KeyF9)
	old := b.similar
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyF9)
	if old.ctx.Err() == nil || applyPackMessage(&p, stale()) != nil || b.similar.next != 0 {
		t.Fatal("late result accepted")
	}
	applyPackMessage(&p, tea.BlurMsg{})
	if b.similar != nil {
		t.Fatal("scan continued on blur")
	}
}

func TestSimilarLiveBlocked(t *testing.T) {
	p, s := testLibrary(t)
	s.Evaluate = func(context.Context, config.Preset, *library.Ready) (*library.Fade, error) {
		t.Fatal("unexpected live switch")
		return nil, nil
	}
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'g')
	sendLibrary(&p, tea.KeyF9)
	if !p.browser.visible || p.muted || p.browser.similar != nil || !strings.Contains(p.browser.status, "Mute") {
		t.Fatal(p.View().Content)
	}
}
