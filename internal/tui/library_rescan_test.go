package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func rescanLibrary(t *testing.T, p *panel) {
	t.Helper()
	cmd := sendLibrary(p, tea.KeyF5)
	if cmd == nil || !strings.Contains(p.View().Content, "再スキャン中") || sendLibrary(p, tea.KeyF5) != nil {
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
	e := b.entry()
	if b.tab != 1 || b.view().Query != "nam" || len(b.ids) != 3 || len(b.tabs[2].ids) != 1 ||
		e.Path != old.Path || e.Hash == old.Hash || !e.Favorite || e.Recent == 0 || b.draft.Preset.Rig != rig {
		t.Fatal(p.View().Content, e)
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
	rescanLibrary(t, &p)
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
	if b.session.Catalog != before || !b.entry().Favorite || !strings.Contains(p.View().Content, "再スキャン失敗") {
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
	if before != b.session.Catalog || !strings.Contains(p.View().Content, "再スキャン失敗") {
		t.Fatal(p.View().Content)
	}
}
