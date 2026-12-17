package tui

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func addTestIR(t *testing.T, p *panel, frames int) {
	t.Helper()
	b := p.browser
	path := filepath.Join(b.session.Dir, "tail.wav")
	data := []byte("RIFF\x00\x00\x00\x00WAVEfmt \x10\x00\x00\x00" +
		"\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00data\x00\x00\x00\x00")
	data = append(data, make([]byte, frames*2)...)
	binary.LittleEndian.PutUint32(data[4:], uint32(len(data)-8))
	binary.LittleEndian.PutUint32(data[40:], uint32(frames*2))
	data[45] = 64
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	cat, err := library.Scan(b.session.Dir)
	if err != nil {
		t.Fatal(err)
	}
	b.session.Catalog = cat
	b.filter()
	sendLibrary(p, tea.KeyDown)
	sendLibrary(p, '+')
	sendLibrary(p, tea.KeyUp) // Leave the catalog cursor on the NAM.
	if x := b.draft.Preset.Rig.Blocks[1]; x.Kind != "ir" || x.Role != "" {
		t.Fatal(x)
	}
}

func TestLibraryIRRole(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	addTestIR(t, &p, 4097)
	b := p.browser
	role := func() string { return b.draft.Preset.Rig.Blocks[1].Role }
	choose := func(k rune) {
		t.Helper()
		sendLibrary(&p, 'z')
		if view := p.View().Content; !strings.Contains(view, "1 Room") || !strings.Contains(view, "2 Reverb") {
			t.Fatal(view)
		}
		cmd := sendLibrary(&p, k)
		if cmd == nil || !b.busy {
			t.Fatal("missing validation")
		}
		m, _ := p.Update(cmd())
		p = m.(panel)
	}
	choose('1')
	if role() != "room" || !strings.Contains(p.View().Content, "IR room") {
		t.Fatal(p.View().Content)
	}
	choose('2')
	sendLibrary(&p, 'u')
	choose('3')
	if role() != "room" || !strings.Contains(p.View().Content, "4096") {
		t.Fatal(p.View().Content)
	}
	choose('0')
	if role() != "room" || !strings.Contains(b.status, "4096") {
		t.Fatal(b.status)
	}
	sendLibrary(&p, 'z')
	sendLibrary(&p, tea.KeyEsc)
	if !b.visible || p.quitting {
		t.Fatal("cancel left library")
	}
	b.draft.Undo(true)
	if role() != "reverb" {
		t.Fatal("lost redo")
	}
	if err := library.SaveAs(s.Dir, "tail.json", b.draft.Preset); err != nil {
		t.Fatal(err)
	}
	q, err := config.LoadRig(filepath.Join(s.Dir, "tail.json"))
	if err != nil || q.Rig.Blocks[1].Role != "reverb" {
		t.Fatal("round trip", err)
	}
	cmd := sendLibrary(&p, 'v')
	if cmd == nil {
		t.Fatal("missing preview")
	}
	p.Update(cmd())
	if s.Next == nil || s.Next.Preset.Rig.Blocks[1].Role != "reverb" || s.Return == nil || len(s.Return.Preset.Rig.Blocks) != 1 {
		t.Fatal("preview or backup")
	}
}

func TestLibraryIRRoleOffline(t *testing.T) {
	for _, tc := range []struct {
		frames int
		key    rune
		want   string
	}{
		{4096, '3', "cab"}, {96000, '1', "room"}, {96001, '2', ""},
	} {
		p, s := testLibrary(t)
		s.Offline = true
		b := p.browser
		b.visible = true
		addTestIR(t, &p, tc.frames)
		sendLibrary(&p, 'z')
		sendLibrary(&p, tea.KeyEsc)
		if p.quitting || b.prompt != "" {
			t.Fatal("cancel quit offline editor")
		}
		sendLibrary(&p, 'z')
		canceled := sendLibrary(&p, '1')
		sendLibrary(&p, tea.KeyEsc)
		if canceled == nil || p.quitting || !b.visible || b.busy {
			t.Fatal("canceling validation lost the draft")
		}
		sendLibrary(&p, 'z')
		cmd := sendLibrary(&p, tc.key)
		p.Update(canceled())
		if !b.busy || b.draft.Preset.Rig.Blocks[1].Role != "" {
			t.Fatal("stale result superseded newer selection")
		}
		if cmd == nil {
			t.Fatal("missing command")
		}
		p.Update(cmd())
		if got := b.draft.Preset.Rig.Blocks[1].Role; got != tc.want || tc.want == "" && !strings.Contains(p.View().Content, "96000") {
			t.Fatal(tc.frames, p.View().Content)
		}
	}
}

func TestLibraryLiveIRRoleCancel(t *testing.T) {
	p, s := livePanel(t, true)
	addTestIR(t, &p, 4097)
	b := p.browser
	sendLibrary(&p, 'z')
	cmd := sendLibrary(&p, '2')
	if cmd == nil || !b.busy || p.muted {
		t.Fatal("validation disturbed live rig")
	}
	sendLibrary(&p, 'm')
	sendLibrary(&p, tea.KeyEsc)
	if !b.visible || b.exitAction != "back" {
		t.Fatal("missing discard confirmation")
	}
	sendLibrary(&p, 'y')
	m, _ := p.Update(cmd())
	if !m.(panel).muted || !p.controls.Muted() || b.busy || b.visible || b.draft.Preset.Rig.Blocks[1].Role != "" || s.Next != nil {
		t.Fatal("late edit applied after cancellation")
	}
}

func TestLibraryIRRoleReselect(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	addTestIR(t, &p, 4097)
	b := p.browser
	choose := func(key rune) {
		t.Helper()
		sendLibrary(&p, 'z')
		cmd := sendLibrary(&p, key)
		if cmd == nil {
			t.Fatal("reselecting a role skipped WAV validation")
		}
		m, _ := p.Update(cmd())
		p = m.(panel)
	}
	choose('0')
	if !strings.Contains(p.View().Content, "4096") {
		t.Fatal("unassigned long IR accepted", p.View().Content)
	}
	choose('1')
	before := b.draft.Preset.Rig
	b.draft.Rename("pending redo")
	b.draft.Undo(false)
	choose('1')
	if b.status != "" || b.draft.Preset.Rig != before {
		t.Fatal("unchanged role modified draft", b.status)
	}
	if err := os.Remove(filepath.Join(s.Dir, "tail.wav")); err != nil {
		t.Fatal(err)
	}
	choose('1')
	if !strings.Contains(p.View().Content, "Stage 2 IR Not found") || b.draft.Preset.Rig != before {
		t.Fatal(p.View().Content)
	}
	b.draft.Undo(true)
	if b.draft.Preset.Name != "pending redo" {
		t.Fatal("reselection cleared redo")
	}
}

func TestLibraryIRDir(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	addTestIR(t, &p, 64)
	dir := t.TempDir()
	const rig = `schema_version = 1
name = "external IR"
input_db = 0
output_db = 0
[[blocks]]
id = "cab"
kind = "ir"
file = "tail.wav"
`
	if err := os.WriteFile(filepath.Join(dir, "cab.toml"), []byte(rig), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := library.ScanWithDirs(dir, config.AssetDirs{IRDir: s.Dir})
	want := filepath.Join(s.Dir, "tail.wav")
	if err != nil || len(c.Entries) != 1 || c.Entries[0].Stages[0].Path != want {
		t.Fatal(c, err)
	}
	d := &p.browser.draft
	if err := d.Apply("enter", c.Entries[0]); err != nil || d.Preset.Rig.Blocks[0].File != want {
		t.Fatal(err)
	}
	if err := library.SaveAs(s.Dir, "pinned.toml", d.Preset); err != nil {
		t.Fatal(err)
	}
	q, err := config.LoadRigWithDirs(filepath.Join(s.Dir, "pinned.toml"), config.AssetDirs{IRDir: dir})
	if err != nil || q.Rig.Blocks[0].File != want {
		t.Fatal(q, err)
	}
}
