package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

func rescanLibrary(t *testing.T, p *panel) {
	t.Helper()
	cmd := sendLibrary(p, tea.KeyF5)
	if cmd == nil || !strings.Contains(p.View().Content, "Rescanning") || sendLibrary(p, tea.KeyF5) != nil {
		t.Fatal(p.View().Content)
	}
	before := p.browser.session.Catalog
	msg := cmd()
	if before != p.browser.session.Catalog {
		t.Fatal("worker modified the session")
	}
	m, _ := p.Update(msg)
	*p = m.(panel)
	if p.browser.busy || p.browser.rescanning {
		t.Fatal("rescan did not finish")
	}
}

// Simulate F5 discovering a different set of configured folders. The
// destination owns an independent Show, even if its Rig names match.
func rescanOtherLibrary(t *testing.T, p *panel, show library.Show) *library.Catalog {
	t.Helper()
	c, err := library.Scan(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	next, err := c.PrepareSelection(p.browser.session.Catalog)
	if err != nil || next == nil {
		t.Fatal("missing destination", err)
	}
	next.Show = show
	if sendLibrary(p, tea.KeyF5) == nil {
		t.Fatal("rescan did not start", p.View().Content)
	}
	applyPackMessage(p, rescanResult{owner: p.browser, id: p.browser.scanID, catalog: c, restored: next})
	return c
}

func TestRescanPracticeSong(t *testing.T) {
	for _, key := range []rune{'s', 'd'} {
		p, s := practiceScreen(t)
		showKeys(&p, tea.KeyF6, 's', 'c', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyEnter)
		openPracticeWAV(t, &p, practiceWAV(t, 48000))
		showKeys(&p, '-', tea.KeyEsc, 'i')
		old := s.Catalog
		rescanLibrary(t, &p)
		if p.confirm != nil || !p.practiceUnsaved() {
			t.Fatal("ordinary rescan interrupted Practice")
		}
		original := s.Catalog
		rescanOtherLibrary(t, &p, library.Show{})
		panelView(t, p, "Unsaved Practice", "Change library?")
		sendLibrary(&p, tea.KeyEsc)
		if s.Catalog != original || s.SongIndex != 1 || !p.practiceUnsaved() || p.browser.busy {
			t.Fatal("cancel detached the song or left rescan busy")
		}
		next := rescanOtherLibrary(t, &p, library.Show{})
		if key == 's' {
			s.ShowError = os.ErrPermission
			sendLibrary(&p, key)
			panelView(t, p, "Song save failed")
			if !p.practiceUnsaved() || s.Catalog != original || s.SongIndex != 1 {
				t.Fatal("failed save replaced the original Show")
			}
			s.ShowError = nil
		}
		sendLibrary(&p, key)
		if s.Catalog != next || s.SongIndex != 0 || p.practiceUnsaved() || p.practice.song != nil || p.practice.track != nil {
			t.Fatal("old song carried over to new library")
		}
		reopened := &library.Session{Catalog: old}
		reopened.RestoreSelection()
		if reopened.ShowError != nil || len(reopened.Show.Songs) != 1 {
			t.Fatal("missing original song", reopened.ShowError)
		}
		saved := reopened.Show.Songs[0].Practice
		if key == 's' && (saved == nil || saved.Settings.Speed != 95) || key == 'd' && saved != nil {
			t.Fatal("wrong Practice saved to original Show", saved)
		}
	}
}

func TestRescanMIDIBindings(t *testing.T) {
	p, s := showPanel(t)
	s.Show.Bindings = []library.Binding{{Action: "Delay", CC: 30}}
	applyPackMessage(&p, midiEvent{number: 30, value: 127})
	sendLibrary(&p, 'i')
	original := s.Catalog
	rescanOtherLibrary(t, &p, library.Show{})
	if s.Catalog != original || p.browser.busy {
		t.Fatal("replaced the mapping for a held pedal")
	}
	applyPackMessage(&p, midiEvent{number: 30})
	if p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("lost pedal release")
	}
	next := rescanOtherLibrary(t, &p, library.Show{})
	if s.Catalog != next {
		t.Fatal("retry after release did not work")
	}
}

func TestRescanMIDIBindingsChannel(t *testing.T) {
	for _, channel := range []byte{0, 1} {
		p, _ := showPanel(t)
		applyPackMessage(&p, midiEvent{number: 30, value: 127})
		sendLibrary(&p, 'i')
		rescanOtherLibrary(t, &p, library.Show{Channel: int(channel), Bindings: []library.Binding{{Action: "Delay", CC: 30}}})
		sendLibrary(&p, tea.KeyEsc)
		applyPackMessage(&p, midiEvent{channel: channel, number: 30, value: 127})
		if p.controls.Settings().FX.Delay.Enabled != (channel != 0) {
			t.Errorf("wrong first pedal edge on channel %d", channel)
		}
	}
}

func TestLibraryRescan(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	write := func(name, contents string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("b.nam", "{}")
	write("c.nam", "{}")
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	for _, key := range []rune{tea.KeyEnter, tea.KeyDelete, tea.KeyDown, tea.KeyTab, tea.KeyDown, tea.KeyEnter, 'f', '/', 'n', 'a', 'm', tea.KeyEnter} {
		sendLibrary(&p, key)
	}
	b := p.browser
	rig := b.draft.Preset.Rig
	old := b.entry()
	write("a.nam", "{}")
	write("c.nam", `{"metadata":{"name":"changed"}}`)
	write("cab.wav", "data")
	rescanLibrary(t, &p)
	if !strings.Contains(p.View().Content, "+2 Edit1 Del0 Skip0") {
		t.Fatal(p.View().Content)
	}
	rescanLibrary(t, &p)
	if !strings.Contains(p.View().Content, "+0 Edit0 Del0 Skip0") {
		t.Fatal(p.View().Content)
	}
	e := b.entry()
	if b.tab != 1 || b.view().Query != "nam" || len(b.ids) != 3 || len(b.tabs[2].ids) != 1 ||
		e.Path != old.Path || e.Hash == old.Hash || !e.Favorite || e.Recent == 0 || b.draft.Preset.Rig != rig {
		t.Fatal(p.View().Content, e)
	}
	if sendLibrary(&p, tea.KeyEnter) != nil || b.draft.Preset.Rig != rig {
		t.Fatal("rescan silently selected a changed file")
	}
	reopened := openOfflineLibrary(t, root).browser
	if reopened.entry().Path != e.Path || !reopened.session.UndoRecentDeletion() || reopened.session.Entries[1].Recent == 0 {
		t.Fatal(reopened.session.Entries)
	}
	if !b.session.UndoRecentDeletion() || b.session.Entries[1].Recent == 0 || b.session.Entries[0].Recent != 0 {
		t.Fatal(b.session.Entries)
	}
	if err := os.Remove(old.Path); err != nil {
		t.Fatal(err)
	}
	write("invalid.nam", "not JSON")
	rescanLibrary(t, &p)
	if !strings.Contains(p.View().Content, "+0 Edit0 Del1 Skip1") {
		t.Fatal(p.View().Content)
	}
	if len(b.ids) != 2 || b.entry().Favorite || b.entry().Path == old.Path || !b.session.RedoRecentDeletion() || b.session.Entries[1].Recent != 0 {
		t.Fatal(b.session.Entries)
	}
}

func TestRescanConfiguredFolders(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	late := filepath.Join(root, "new")
	cfg := config.Config{AssetDirs: config.AssetDirs{ModelDir: t.TempDir()}, RigDir: late}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, cfg.ModelDir)
	p.browser.session.ReplaceCatalog(c)
	sendLibrary(&p, tea.KeyTab)
	if openOfflineLibrary(t, cfg.ModelDir).browser.tab != 0 {
		t.Fatal("missing directory caused another library's state to be overwritten")
	}
	if err := os.Mkdir(late, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(late, "amp.nam"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	other, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	reopened := &library.Session{Catalog: other}
	reopened.RestoreSelection()
	if reopened.ActiveTab() != "nam" {
		t.Fatal("state changed with folder availability")
	}
	rescanLibrary(t, &p)
	b := p.browser
	if b.entry().Name != "amp.nam" || b.session.Skipped != 0 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'f')
	before := b.session.Catalog
	if err := os.Rename(late, late+"-moved"); err != nil {
		t.Fatal(err)
	}
	// A configured root can disappear while other roots still exist.
	rescanLibrary(t, &p)
	if b.session.Catalog != before || !b.entry().Favorite || !strings.Contains(p.View().Content, "Rescan failed") {
		t.Fatal(p.View().Content)
	}
	if err := os.Rename(late+"-moved", late); err != nil {
		t.Fatal(err)
	}
	rescanLibrary(t, &p)
	if !b.entry().Favorite || b.session.Catalog == before {
		t.Fatal("failed to recover after directory returned")
	}
	before = b.session.Catalog
	if err := os.Rename(late, late+"-moved"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(late, nil, 0600); err != nil {
		t.Fatal(err)
	}
	rescanLibrary(t, &p)
	if before != b.session.Catalog || !strings.Contains(p.View().Content, "Rescan failed") {
		t.Fatal(p.View().Content)
	}
}

func TestRescanReloadsConfig(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Dir(path)
	base, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write := func(file, contents string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(file), 0700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	old := "model_dir = 'old'\n" + string(base)
	write(path, old)
	write(filepath.Join(root, "old", "old.nam"), "{}")
	cfg, err := config.LoadResolved("")
	if err != nil {
		t.Fatal(err)
	}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, cfg.ModelDir)
	b := p.browser
	b.session.ReplaceCatalog(c)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, 'f')
	rig := b.draft.Preset.Rig
	for _, bad := range []string{"[invalid", "ir_dir='missing'\n" + old, string(base)} {
		write(path, bad)
		rescanLibrary(t, &p)
		if b.session.Catalog != c || !b.entry().Favorite || !strings.Contains(b.status, "Rescan failed") {
			t.Fatal(p.View().Content)
		}
	}
	write(filepath.Join(root, "models", "amp.nam"), "{}")
	write(filepath.Join(root, "irs", "cab.wav"), "data")
	const header = "schema_version=1\nname='new'\ninput_db=0\noutput_db=-18\n"
	write(filepath.Join(root, "presets", "clean.toml"), header+"model_file='amp.nam'\n")
	write(filepath.Join(root, "rigs", "combo.toml"), header+"[[blocks]]\nid='amp'\nkind='nam'\nfile='amp.nam'\n[[blocks]]\nid='cab'\nkind='ir'\nfile='cab.wav'\n")
	next := "model_dir='models'\nir_dir='irs'\npreset_dir='presets'\nrig_dir='rigs'\n" + string(base)
	write(path, next)
	rescanLibrary(t, &p)
	if b.session.Dir != filepath.Join(root, "rigs") || b.draft.Preset.Rig != rig || b.entry().Favorite || b.entry().Recent != 0 || !b.session.Offline {
		t.Fatal(p.View().Content)
	}
	for tab := 1; tab <= 4; tab++ {
		if len(b.tabs[tab].ids) != 1 {
			t.Fatalf("tab %d: %v", tab, b.session.Entries)
		}
	}
	preset := b.session.Entries[b.tabs[3].ids[0]]
	combo := b.session.Entries[b.tabs[4].ids[0]]
	if preset.Stages[0].Path != filepath.Join(root, "models", "amp.nam") || combo.Stages[1].Path != filepath.Join(root, "irs", "cab.wav") {
		t.Fatal(preset, combo)
	}
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, 'f')
	write(path, old)
	rescanLibrary(t, &p)
	if b.tab != 1 || !b.entry().Favorite || b.entry().Recent == 0 || b.entry().Name != "old.nam" {
		t.Fatal(p.View().Content)
	}
	write(path, next)
	rescanLibrary(t, &p)
	if b.tab != 2 || !b.entry().Favorite || b.entry().Name != "cab.wav" {
		t.Fatal(p.View().Content)
	}
}

func TestRescanExplicitDirectoryAndFile(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	root := t.TempDir()
	t.Chdir(root)
	const settings = `schema_version = 1
[audio]
input_device="in"
output_device="out"
input_channel=0
sample_rate_hz=48000
block_frames=128
`
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "tone.toml"), []byte("schema_version=1\nname='tone'\ninput_db=0\noutput_db=-12\nmodel_file='amp.nam'"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile("custom.toml", []byte(settings), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadResolved("custom.toml")
	if err != nil {
		t.Fatal(err)
	}
	cfg.LibraryDir = dir
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, dir)
	p.browser.session.ReplaceCatalog(c)
	sendLibrary(&p, 'f')
	if err := os.WriteFile("custom.toml", []byte("model_dir='models'\nrig_dir='other'\n"+settings), 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(t.TempDir())
	rescanLibrary(t, &p)
	e := p.browser.entry()
	if !e.Favorite || p.browser.session.Dir != dir || e.Stages[0].Path != filepath.Join(root, "models", "amp.nam") {
		t.Fatal(e)
	}
}

func TestRescanSummary(t *testing.T) {
	before := &library.Catalog{Entries: []library.Entry{{Path: "z", Hash: "old"}, {Path: "a", Hash: "keep", Favorite: true}, {Path: "b", Hash: "gone"}}}
	after := &library.Catalog{Entries: []library.Entry{{Path: "a", Hash: "keep", Recent: 3}, {Path: "c", Hash: "gone"}, {Path: "z", Hash: "new"}}}
	if got := rescanSummary(before, after); got != "3 files  +1 Edit1 Del1 Skip0" {
		t.Fatal(got)
	}
}

func TestLibraryRescanThroughEmptyList(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	file := s.Entries[0].Path
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	rescanLibrary(t, &p)
	if len(p.browser.ids) != 0 {
		t.Fatal("expected an empty catalog")
	}
	if err := os.WriteFile(file, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	rescanLibrary(t, &p)
	draft := p.browser.draft.Preset.Rig
	if sendLibrary(&p, tea.KeyEnter) != nil || p.browser.draft.Preset.Rig != draft {
		t.Fatal("selected a replacement without explicit navigation")
	}
	panelView(t, p, "Changed")
	sendLibrary(&p, tea.KeyHome)
	if p.browser.reselect {
		t.Fatal("explicit selection was ignored")
	}
}
