package tui

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

func TestDualCabGuide(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	testCapture(t, dir)
	for name, body := range map[string]string{
		"a.wav":      "524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff7f",
		"b.wav":      "524946462600000057415645666d7420100000000100010080bb0000007701000200100064617461020000000040",
		"stereo.wav": "524946462800000057415645666d7420100000000100020080bb000000ee0200040010006461746104000000ff7fff7f",
	} {
		raw, err := hex.DecodeString(body)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, dir)
	p.width, p.height = 38, 10
	b := p.browser
	checkLibraryView(t, p, "3 Dual Cab")
	choose := func() {
		t.Helper()
		sendLibrary(&p, '3')
		checkLibraryView(t, p, "Select Head NAM")
		sendLibrary(&p, tea.KeyEnter)
		checkLibraryView(t, p, "left mono Cab IR", "a.wav")
		sendLibrary(&p, 'h')
		sendLibrary(&p, tea.KeyEnter)
		checkLibraryView(t, p, "right mono Cab IR", "Left a.wav", "b.wav")
	}
	choose()
	sendLibrary(&p, tea.KeyEsc)
	if b.unsaved() || b.starter != nil {
		t.Fatal("cancel changed draft")
	}
	choose()
	sendLibrary(&p, tea.KeyEnd)
	checkLibraryView(t, p, "stereo.wav")
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if b.unsaved() || b.busy || b.status == "" {
		t.Fatal("accepted a stereo branch")
	}
	choose()
	deliverAmp(t, &p, sendLibrary(&p, tea.KeyEnter))
	if b.status != "" {
		t.Fatal("stale error after retry:", b.status)
	}
	q := b.draft.Preset
	r := q.Rig
	if !b.unsaved() || len(r.Blocks) != 3 || r.Blocks[0].Role != "amp_head" || r.Blocks[0].Branch != "" || r.Mixer == nil || !r.Mixer.AutoAlign || r.Mixer.Left.Pan != -35 || r.Mixer.Right.Pan != 35 {
		t.Fatal(p.View().Content)
	}
	for i, branch := range []string{"left", "right"} {
		cab := r.Blocks[i+1]
		if cab.Branch != branch || cab.Role != "cab" || cab.Mix != 1 || cab.SHA256 == "" || filepath.Base(cab.File) != []string{"a.wav", "b.wav"}[i] {
			t.Fatal(cab)
		}
	}
	if err := library.SaveAs(dir, "dual.toml", q); err != nil {
		t.Fatal(err)
	}
	saved, err := config.LoadRig(filepath.Join(dir, "dual.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if saved.Rig.Mixer == nil || *saved.Rig.Mixer != *r.Mixer {
		t.Fatal("lost mixer")
	}
	if _, err := saved.Rig.Prepare(); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 'c')
	checkLibraryView(t, p, "Auto Align")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, 'u')
	if b.unsaved() || len(b.draft.Preset.Rig.Blocks) != 0 || b.draft.Preset.Rig.Mixer != nil {
		t.Fatal("partial undo")
	}
}
