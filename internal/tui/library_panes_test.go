package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestLibraryPanes(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	write := func(file, name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, file), []byte(`{"metadata":{"name":"`+name+`","modeled_by":"作者\n","license":"CC","source":"site"}}`), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.nam", "Clean")
	write("b.nam", "歪み")
	p := openOfflineLibrary(t, dir)
	preview := func() string {
		t.Helper()
		var right []string
		lines := strings.Split(p.View().Content, "\n")
		if len(lines) > p.height {
			t.Fatal(lines)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > p.width {
				t.Fatal(line)
			}
			if _, value, ok := strings.Cut(line, " │ "); ok {
				right = append(right, value)
			}
		}
		return strings.Join(right, "\n")
	}
	for _, size := range [][2]int{{74, 10}, {80, 24}, {160, 40}} {
		p.width, p.height = size[0], size[1]
		got := preview()
		for _, want := range []string{"Clean", "a.nam", "作者", "CC", "site", "SHA256"} {
			if !strings.Contains(got, want) {
				t.Fatal(got)
			}
		}
	}
	sendLibrary(&p, tea.KeyDown)
	if got := preview(); !strings.Contains(got, "歪み") || strings.Contains(got, "Clean") {
		t.Fatal(got)
	}
	write("b.nam", "Updated")
	if strings.Contains(preview(), "Updated") {
		t.Fatal("reread on render")
	}
	rescanLibrary(t, &p)
	if !strings.Contains(preview(), "Updated") {
		t.Fatal(preview())
	}
	sendLibrary(&p, 'g')
	if !strings.Contains(preview(), "選択なし") {
		t.Fatal(preview())
	}
	sendLibrary(&p, 'g')
	sendLibrary(&p, 'a')
	if preview() != "" {
		t.Fatal("modal should have full width")
	}
	sendLibrary(&p, tea.KeyEsc)
	p.width = 73
	if preview() != "" {
		t.Fatal("narrow layout")
	}
	p.width = 80
	if !strings.Contains(preview(), "Updated") {
		t.Fatal(preview())
	}
}
