package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func pagedLibrary(t *testing.T) panel {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	for i := range 37 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d.nam", i)), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return openOfflineLibrary(t, dir)
}

func TestLibraryPageKeys(t *testing.T) {
	p := pagedLibrary(t)
	dir := p.browser.session.Dir
	check := func(key rune, want int) {
		t.Helper()
		sendLibrary(&p, key)
		if p.browser.cursor != want || p.browser.session.Clock != 0 {
			t.Fatal(key, p.browser.cursor, want)
		}
	}
	for _, tc := range [][3]int{{80, 24, 15}, {80, 40, 20}, {60, 24, 10}, {38, 10, 1}, {38, 11, 1}} {
		p.width, p.height = tc[0], tc[1]
		check(tea.KeyHome, 0)
		check(tea.KeyPgDown, tc[2])
		check(tea.KeyEnd, 36)
		check(tea.KeyPgDown, 36)
		check(tea.KeyPgUp, 36-tc[2])
	}
	if got := openOfflineLibrary(t, dir).browser.cursor; got != 35 {
		t.Fatal(got)
	}
	sendLibrary(&p, 'f')
	check(tea.KeyHome, 0)
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'g')
	check(tea.KeyEnd, 1)
	sendLibrary(&p, tea.KeyTab)
	sendLibrary(&p, tea.KeyTab)
	check(tea.KeyEnd, 0)
}

func checkLibraryView(t *testing.T, p panel, want ...string) string {
	t.Helper()
	view := p.View().Content
	lines := strings.Split(view, "\n")
	if len(lines) > p.height {
		t.Fatal(view)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > p.width {
			t.Fatalf("width %d: %q", p.width, line)
		}
	}
	for _, text := range want {
		if !strings.Contains(view, text) {
			t.Fatalf("missing %q\n%s", text, view)
		}
	}
	return view
}

func TestLibraryPageAfterEmptyAll(t *testing.T) {
	p := pagedLibrary(t)
	for _, key := range []rune{'/', 'x', tea.KeyEnter} {
		sendLibrary(&p, key)
	}
	for _, tc := range [][3]int{{38, 11, 1}, {53, 12, 1}, {54, 13, 2}, {80, 24, 15}, {60, 20, 9}, {38, 10, 1}, {73, 20, 9}, {74, 20, 11}, {74, 10, 1}} {
		p.width, p.height = tc[0], tc[1]
		empty := checkLibraryView(t, p, "None", "clear")
		sendLibrary(&p, tea.KeyTab)
		sendLibrary(&p, tea.KeyHome)
		got := checkLibraryView(t, p, "00.nam")
		if strings.Count(empty, "\n") != strings.Count(got, "\n") || strings.Contains(got, " │ ") != (p.width >= 74) {
			t.Fatal(empty, got)
		}
		if p.height > 10 {
			for i := range tc[2] {
				if !strings.Contains(got, fmt.Sprintf("%02d.nam", i)) {
					t.Fatal(got)
				}
			}
		}
		sendLibrary(&p, tea.KeyPgDown)
		checkLibraryView(t, p, fmt.Sprintf("%02d.nam", tc[2]))
		if p.browser.cursor != tc[2] {
			t.Fatal(p.browser.cursor)
		}
		sendLibrary(&p, tea.KeyPgUp)
		if p.browser.cursor != 0 {
			t.Fatal(p.browser.cursor)
		}
		m, _ := p.Update(tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift})
		p = m.(panel)
	}
}

func TestLibraryEmptyHintsAndModes(t *testing.T) {
	p, _ := livePanel(t, true)
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'o')
	sendLibrary(&p, 'g')
	checkLibraryView(t, p, "Live", "m Mute  ★  RECENT", "sample.nam")
	sendLibrary(&p, 'f')
	checkLibraryView(t, p, "Live", "m Mute  ★  RECENT", "g clear ★")
	for _, key := range []rune{'/', 'x', tea.KeyEnter} {
		sendLibrary(&p, key)
	}
	checkLibraryView(t, p, "clear", "g clear ★")
	sendLibrary(&p, 'm')
	checkLibraryView(t, p, "Muted  ★  RECENT", "g clear ★")
	p = openOfflineLibrary(t, t.TempDir())
	p.width, p.height = 38, 10
	sendLibrary(&p, 'o')
	sendLibrary(&p, 'g')
	checkLibraryView(t, p, "Offline  ★  RECENT", "No usable NAM files", "F2", "F5")
	p.browser.session.Skipped = 1
	checkLibraryView(t, p, "F3", "Skipped", "F5")
	p.browser.session.Skipped = 0
	p.browser.loadFailures = map[string]string{"bad": "error"}
	checkLibraryView(t, p, "F3", "Errors", "F5")
}

func TestLibraryEmptyHintsByTab(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, name := range []string{"broken.NAM", "large.wav", "broken.toml"} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, name)
			if err := os.WriteFile(path, []byte("{"), 0600); err != nil {
				t.Fatal(err)
			}
			if name == "large.wav" {
				if err := os.Truncate(path, 1<<20+1); err != nil {
					t.Fatal(err)
				}
			}
			p := openOfflineLibrary(t, root)
			p.width, p.height = 38, 10
			for _, kind := range libraryKinds {
				want := "None: No files in this tab"
				switch {
				case kind == "nam" && name == "broken.NAM":
					want = "NAM files skipped · F3 details"
				case kind == "nam":
					want = "No usable NAM files"
				case kind == "all", kind == "ir" && name == "large.wav":
					want = "None: F3 Skipped/errors F5 Refresh"
				case name == "broken.toml" && (kind == "preset" || kind == "rig"):
					want = "None: F2 Paths F3 Skipped F5 Refresh"
				}
				checkLibraryView(t, p, want)
				sendLibrary(&p, tea.KeyTab)
			}
			if err := os.Rename(path, path+".txt"); err != nil {
				t.Fatal(err)
			}
			rescanLibrary(t, &p)
			for _, kind := range libraryKinds {
				want := "None: No files in this tab"
				if kind == "all" || kind == "nam" {
					want = "No usable NAM files"
				}
				checkLibraryView(t, p, want)
				sendLibrary(&p, tea.KeyTab)
			}
		})
	}
}

func TestLibraryPageHelpBothModes(t *testing.T) {
	p, _ := testLibrary(t)
	sendLibrary(&p, 'i')
	for _, offline := range []bool{false, true} {
		if offline {
			p = openOfflineLibrary(t, t.TempDir())
		}
		p.width, p.height = 38, 10
		sendLibrary(&p, '?')
		mode := "v Preview"
		if offline {
			mode = "Esc / q"
		}
		checkLibraryView(t, p, "PgUp/PgDn", "Home/End", "F9 Similar", mode)
		for _, query := range []string{"pgup", "pgdn", "home", "end", "pgdn home", mode} {
			sendLibrary(&p, '/')
			for _, r := range query {
				sendLibrary(&p, r)
			}
			hits := p.browser.helpSearch.hits
			if len(hits) == 0 || hits[0].page != 1 {
				t.Fatalf("%q: %s", query, p.View().Content)
			}
			view := checkLibraryView(t, p, "Key bindings")
			if query != mode && !strings.Contains(view, "Home/End First/Last") {
				t.Fatal(view)
			}
			sendLibrary(&p, tea.KeyEsc)
		}
	}
}

func TestEnglishLibraryLayouts(t *testing.T) {
	p, _ := livePanel(t, true)
	b := p.browser
	b.original.Name = "Muted 音🎸"
	for _, size := range [][2]int{{38, 10}, {38, 11}, {53, 10}, {54, 10}, {73, 11}, {74, 11}, {80, 24}} {
		p.width, p.height = size[0], size[1]
		b.prompt = ""
		view := checkLibraryView(t, p, "Live", "m Mute", "Playing", "Muted 音🎸", "Selected", "Draft Rig", "Enter Replace stage in draft", "+ Add", "v Preview", "p Apply", "Esc Back")
		if strings.Contains(view, "u Unmute") {
			t.Fatal(view)
		}
		if size == [2]int{38, 10} || size == [2]int{80, 24} {
			t.Logf("%dx%d\n%s", p.width, p.height, ansi.Strip(view))
		}
		for _, prompt := range []string{"Filter", "Name", "Save As", "Pitch"} {
			b.prompt = prompt
			b.text = strings.Repeat("音色🎸", 50)
			checkLibraryView(t, p, "m Mute", "▏", "Enter", "Esc Back")
		}
		for _, prompt := range []string{"PurgeRecent", "PurgeHistory"} {
			b.prompt = prompt
			checkLibraryView(t, p, "all tabs", "Cannot undo", "y Purge", "n / Esc Back")
		}
	}
	b.prompt = ""
	for _, msg := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}, tea.WindowSizeMsg{Width: 38, Height: 9}} {
		p.mute(false)
		m, _ := p.Update(msg)
		q := m.(panel)
		if !q.muted || !q.controls.Muted() {
			t.Fatal("expected mute")
		}
		checkLibraryView(t, q, "Muted")
	}
}
