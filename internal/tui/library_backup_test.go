package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestDraftRecovery(t *testing.T) {
	root := t.TempDir()
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	open := func() panel {
		p := openOfflineLibrary(t, root)
		s := p.browser.session
		s.EnableBackup()
		p.browser = newBrowser(s, p.browser.original)
		return p
	}
	p := open()
	for _, key := range "r未完成" {
		sendLibrary(&p, key)
	}
	sendLibrary(&p, tea.KeyEnter)
	files, err := filepath.Glob(filepath.Join(state, "fretty", "library", "*.draft"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if st, err := os.Stat(files[0]); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal(st, err)
	}
	p = open()
	if !strings.Contains(p.View().Content, "未完成") || p.browser.unsaved() {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'y')
	if !p.browser.unsaved() || p.browser.draft.Preset.Name != "未完成" {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'u')
	if open().browser.prompt != "" {
		t.Fatal("undo did not clear backup")
	}
	if err := os.WriteFile(files[0], []byte("{"), 0600); err != nil {
		t.Fatal(err)
	}
	if got := open(); got.browser.prompt != "" || !strings.Contains(got.browser.status, "failed") {
		t.Fatal(got.View().Content)
	}
}

func TestLiveDraftRecovery(t *testing.T) {
	p, s := testLibrary(t)
	s.EnableBackup()
	sendLibrary(&p, tea.KeyLeft)
	sendLibrary(&p, 'a')
	sendLibrary(&p, 'i')
	sendLibrary(&p, 'd')
	reopen := func() panel {
		q := p
		q.browser = newBrowser(s, p.browser.original)
		sendLibrary(&q, 'i')
		return q
	}
	q := reopen()
	if q.browser.prompt != "Recover" {
		t.Fatal(q.View().Content)
	}
	sendLibrary(&q, 'y')
	if g := q.browser.draft.Preset.GainMemory; g.Active != "B" || g.OtherInput != -1 {
		t.Fatal(g)
	}
	if !q.muted || s.Next != nil || len(q.browser.draft.Preset.Rig.Blocks) != 2 || q.browser.draft.Index != 1 {
		t.Fatal(q.View().Content)
	}
	sendLibrary(&q, 'q')
	sendLibrary(&q, 'y')
	if reopen().browser.prompt != "" {
		t.Fatal("discarded backup")
	}
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'd')
	q = reopen()
	sendLibrary(&q, 'd')
	if q.browser.unsaved() || reopen().browser.prompt != "" {
		t.Fatal("declined recovery")
	}
	sendLibrary(&p, 'd')
	for _, k := range "sbackup.toml" {
		sendLibrary(&p, k)
	}
	cmd := sendLibrary(&p, tea.KeyEnter)
	if cmd == nil {
		t.Fatal("save")
	}
	p.Update(cmd())
	if reopen().browser.prompt != "" || p.browser.unsaved() {
		t.Fatal(p.View().Content)
	}
}
