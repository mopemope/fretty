package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestLibraryExclusions(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	for _, name := range []string{"bad.nam", "invalid.toml", "large.wav"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("{"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Truncate(filepath.Join(root, "large.wav"), 1<<20+1); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("bad.nam", filepath.Join(root, "link\n.nam")); err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, root)
	p.width, p.height = 38, 10
	sendLibrary(&p, tea.KeyF3)
	v := p.browser.paths
	if v == nil || p.browser.session.Skipped != 4 || len(v.text) != 8 {
		t.Fatalf("%+v", v)
	}
	text := strings.Join(v.text, " ")
	for _, part := range []string{"bad.nam", "invalid.toml", "Exceeds", "Symbolic link", `link\n.nam`} {
		if !strings.Contains(text, part) {
			t.Fatalf("%q missing in %q", part, text)
		}
	}
	sendLibrary(&p, tea.KeyEnd)
	if v.top == 0 || !strings.Contains(p.View().Content, "F3") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	if p.browser.paths != nil {
		t.Fatal("still open")
	}
}

func TestLibraryFailedSelection(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	path := filepath.Join(root, "tone.toml")
	if err := os.WriteFile(path, []byte("schema_version=1\nname='tone'\ninput_db=0\noutput_db=-12\nmodel_file='gone.nam'"), 0600); err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, root)
	for range 2 {
		cmd := sendLibrary(&p, tea.KeyEnter)
		if cmd == nil {
			t.Fatal(p.View().Content)
		}
		m, _ := p.Update(cmd())
		p = m.(panel)
	}
	sendLibrary(&p, tea.KeyF3)
	v := p.browser.paths
	if v == nil || len(v.text) != 2 || !strings.Contains(v.text[0], "gone.nam") || !strings.Contains(v.text[1], "tone.toml") {
		t.Fatalf("%+v", v)
	}
	sendLibrary(&p, tea.KeyF3)
	sendLibrary(&p, tea.KeyTab) // The failed preset is still listed, but there are no NAM files.
	checkLibraryView(t, p, "None: No files F2 Paths F5 Refresh")
	rescanLibrary(t, &p)
	sendLibrary(&p, tea.KeyF3)
	if !strings.Contains(p.View().Content, "No skipped or failed files") {
		t.Fatal(p.View().Content)
	}
}
