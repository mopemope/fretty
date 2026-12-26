package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/library"
)

func draftLibrary(t *testing.T) (func() panel, string) {
	t.Helper()
	root := t.TempDir()
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	return func() panel {
		p := openOfflineLibrary(t, root)
		s := p.browser.session
		s.EnableBackup()
		p.browser = newBrowser(s, p.browser.original)
		return p
	}, state
}

func TestDraftConflict(t *testing.T) {
	open, _ := draftLibrary(t)
	a, b := open(), open()
	showKeys(&a, 'r', 'A', tea.KeyEnter)
	showKeys(&b, 'r', 'B', tea.KeyEnter)
	if b.browser.draft.Preset.Name != "B" || !strings.Contains(b.browser.status, "changed") {
		t.Errorf("local edit or warning lost: %q %q", b.browser.draft.Preset.Name, b.browser.status)
	}
	sendLibrary(&b, tea.KeyLeft)
	if !strings.Contains(b.View().Content, "No draft backup") {
		t.Fatal("navigation hid backup warning", b.View().Content)
	}
	sendLibrary(&b, 'u')
	if got := open().browser.recovery.Name; got != "A" {
		t.Fatalf("stale editor changed recovery to %q", got)
	}

	// Two readers of A can both restore, but only the current one may delete.
	undo, discard, decline := open(), open(), open()
	sendLibrary(&undo, 'y')
	sendLibrary(&discard, 'y')
	showKeys(&a, 'r', 'C', tea.KeyEnter)
	sendLibrary(&undo, 'u')
	showKeys(&discard, 'q', 'y')
	if discard.browser.exitAction != "" || discard.browser.unsaved() {
		t.Fatal("could not discard local changes", discard.browser.status)
	}
	sendLibrary(&decline, 'd')
	if got := open().browser.recovery.Name; got != "C" {
		t.Fatalf("stale undo or discard changed recovery to %q", got)
	}
	if decline.browser.prompt != "Recover" || decline.browser.recovery.Name != "C" {
		t.Fatal("delete must ask again about the newer draft", decline.browser.status)
	}
}

func TestDraftConflictWarning(t *testing.T) {
	p, s := testLibrary(t)
	p.width, p.height = 74, 10
	s.EnableBackup()
	showKeys(&p, tea.KeyRight, 'i')
	other := &library.Session{Catalog: s.Catalog}
	other.EnableBackup()
	if err := other.BackupDraft(&p.browser.draft); err != nil {
		t.Fatal(err)
	}
	showKeys(&p, 'd', tea.KeyLeft)
	if !strings.Contains(p.View().Content, "No draft backup") {
		t.Error("compact layout hid warning after navigation", p.View().Content)
	}
	// Discard only the Library draft, then cancel the separate Amp prompt.
	showKeys(&p, 'd', 'q', 'y')
	if p.confirm == nil {
		t.Fatal("missing Amp confirmation")
	}
	sendLibrary(&p, tea.KeyEsc)
	if p.browser.unsaved() || p.browser.backupFailed || strings.Contains(p.View().Content, "no backup") {
		t.Error("discarded draft still shows a backup failure", p.View().Content)
	}
}

func TestPackQuitWithDraftDeleteError(t *testing.T) {
	open, state := draftLibrary(t)
	p := open()
	showKeys(&p, 'r', 'A', tea.KeyEnter, tea.KeyF6)
	files, err := filepath.Glob(filepath.Join(state, "fretty", "library", "*.draft"))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
	if err := os.Rename(files[0], files[0]+".saved"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(files[0], 0700); err != nil {
		t.Fatal(err)
	}
	showKeys(&p, 'q', 'y')
	panelView(t, p, "Cannot delete draft")
	if !p.browser.unsaved() || p.quitting {
		t.Fatal("failed discard lost draft")
	}
}

func TestDraftRecovery(t *testing.T) {
	open, state := draftLibrary(t)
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
