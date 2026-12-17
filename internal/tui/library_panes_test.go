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

func TestLibraryReferenceWarnings(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("a.toml", "schema_version=1\nname='clean'\ninput_db=0\noutput_db=-12\nmodel_file='sample.nam'")
	p := openOfflineLibrary(t, dir)
	p.width, p.height = 74, 10
	for range 3 {
		sendLibrary(&p, tea.KeyTab)
	}
	if !strings.Contains(p.View().Content, "! 1段 NAM 一覧なし") {
		t.Fatal(p.View().Content)
	}
	write("sample.nam", "{}")
	if !strings.Contains(p.View().Content, "一覧なし") {
		t.Fatal("changed before F5")
	}
	rescanLibrary(t, &p)
	if strings.Contains(p.View().Content, "一覧なし") {
		t.Fatal(p.View().Content)
	}
	b := p.browser
	e := b.entry()
	e.Kind = "rig"
	e.Stages[0].SHA256 = strings.Repeat("a", 64)
	stage := e.Stages[0]
	stage.Path = filepath.Join(dir, "gone.wav")
	stage.Kind = "ir"
	e.Stages = append(e.Stages, stage)
	got := strings.Join(b.filePreview(e, 8), "\n")
	if !strings.Contains(got, "1段 NAM SHA256 不一致") || !strings.Contains(got, "2段 IR 一覧なし") {
		t.Fatal(got)
	}
}
