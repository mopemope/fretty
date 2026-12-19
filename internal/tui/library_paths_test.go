package tui

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestLibraryPaths(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	template, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	models := strings.Repeat("音色", 12)
	base := filepath.Dir(path)
	write := func(body string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	settings := "model_dir = '" + models + "'\nir_dir = '/example/IR'\npreset_dir = '../presets'\nrig_dir = 'rigs'\n" + string(template)
	write(settings)
	cfg, err := config.LoadResolved("")
	if err != nil {
		t.Fatal(err)
	}
	cfg.LibraryDir = t.TempDir()
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	p := openOfflineLibrary(t, cfg.LibraryDir)
	b := p.browser
	b.session.ReplaceCatalog(c)
	p.width, p.height = 38, 10
	write("invalid")
	rescanLibrary(t, &p)
	if b.session.Catalog != c {
		t.Fatal("invalid config replaced the catalog")
	}
	sendLibrary(&p, tea.KeyF2)
	if b.paths == nil {
		t.Fatal(p.View().Content)
	}
	var rows []string
	for {
		lines := strings.Split(p.View().Content, "\n")
		if len(lines) != 10 {
			t.Fatal(lines)
		}
		for _, line := range lines {
			if ansi.StringWidth(line) > 38 {
				t.Fatal(line)
			}
		}
		if len(rows) == 0 {
			rows = append(rows, lines[2:9]...)
		} else {
			rows = append(rows, lines[8])
		}
		top := b.paths.top
		sendLibrary(&p, tea.KeyDown)
		if b.paths.top == top {
			break
		}
	}
	got := withoutFrame(strings.Join(rows, ""))
	got = strings.ReplaceAll(got, " ", "")
	for _, want := range []string{path, "model_dir=" + strconv.Quote(models), filepath.Join(base, models), `ir_dir="/example/IR"`, `preset_dir="../presets"`, cfg.PresetDir, `rig_dir="rigs"`, cfg.RigDir, "--library=" + strconv.Quote(cfg.LibraryDir)} {
		if !strings.Contains(got, strings.ReplaceAll(want, " ", "")) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
	if strings.Contains(got, "YOUR_") {
		t.Fatal("device identifier shown")
	}
	sendLibrary(&p, tea.KeyHome)
	if b.paths.top != 0 {
		t.Fatal("Home did not return to the first line")
	}
	sendLibrary(&p, tea.KeyPgDown)
	if b.paths.top == 0 {
		t.Fatal("no page movement")
	}
	sendLibrary(&p, tea.KeyEsc)
	if b.paths != nil || p.quitting {
		t.Fatal("Esc did not return to list")
	}
	write(strings.Replace(settings, models, "updated", 1))
	p.width, p.height = 80, 30
	sendLibrary(&p, tea.KeyF2)
	if !strings.Contains(p.View().Content, models) || strings.Contains(p.View().Content, "updated") {
		t.Fatal("read pending file edits")
	}
	sendLibrary(&p, tea.KeyF2)
	rescanLibrary(t, &p)
	sendLibrary(&p, tea.KeyF2)
	if !strings.Contains(p.View().Content, `model_dir = "updated"`) {
		t.Fatal(p.View().Content)
	}
}

func TestLibraryPathsNoConfig(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := openOfflineLibrary(t, t.TempDir())
	p.width = 50
	before := p.View().Content
	if !strings.Contains(before, "F2") || !strings.Contains(before, "F5") {
		t.Fatal(before)
	}
	sendLibrary(&p, tea.KeyF2)
	got := p.View().Content
	if !strings.Contains(got, "No config file") || strings.Count(got, "Unset") != 4 {
		t.Fatal(got)
	}
	for _, key := range []rune{tea.KeyTab, 'f', '/', tea.KeyF5, tea.KeyF2} {
		if sendLibrary(&p, key) != nil {
			t.Fatal(key)
		}
	}
	if p.View().Content != before {
		t.Fatal(p.View().Content)
	}
}
