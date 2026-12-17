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
	for _, tc := range [][3]int{{60, 20, 9}, {38, 10, 1}, {73, 20, 9}, {74, 20, 11}, {74, 10, 1}} {
		p.width, p.height = tc[0], tc[1]
		empty := checkLibraryView(t, p, "候補なし", "検索解除")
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
	checkLibraryView(t, p, "LIVE", "m 消音  ★  RECENT", "sample.nam")
	sendLibrary(&p, 'f')
	checkLibraryView(t, p, "LIVE", "m 消音  ★  RECENT", "g ★解除")
	for _, key := range []rune{'/', 'x', tea.KeyEnter} {
		sendLibrary(&p, key)
	}
	checkLibraryView(t, p, "検索解除", "g ★解除")
	sendLibrary(&p, 'm')
	checkLibraryView(t, p, "MUTED  ★  RECENT", "g ★解除")
	p = openOfflineLibrary(t, t.TempDir())
	p.width, p.height = 38, 10
	sendLibrary(&p, 'o')
	sendLibrary(&p, 'g')
	checkLibraryView(t, p, "OFFLINE  ★  RECENT", "素材なし", "F2", "F5")
	p.browser.session.Skipped = 1
	checkLibraryView(t, p, "F3", "除外", "F5")
	p.browser.session.Skipped = 0
	p.browser.loadFailures = map[string]string{"bad": "error"}
	checkLibraryView(t, p, "F3", "読込失敗", "F5")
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
				want := "候補なし 素材なし F2 設定 F5 更新"
				switch {
				case kind == "all", kind == "nam" && name == "broken.NAM", kind == "ir" && name == "large.wav":
					want = "候補なし F3 除外・読込失敗 F5 更新"
				case name == "broken.toml" && (kind == "preset" || kind == "rig"):
					want = "候補なし F2 設定 F3 除外 F5 更新"
				}
				checkLibraryView(t, p, want)
				sendLibrary(&p, tea.KeyTab)
			}
			if err := os.Rename(path, path+".txt"); err != nil {
				t.Fatal(err)
			}
			rescanLibrary(t, &p)
			for range libraryKinds {
				checkLibraryView(t, p, "候補なし 素材なし F2 設定 F5 更新")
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
		mode := "v 試聴"
		if offline {
			mode = "Esc / q"
		}
		checkLibraryView(t, p, "PgUp/PgDn", "Home/End", mode)
		for _, query := range []string{"pgup", "pgdn", "home", "end", "pgdn home", mode} {
			sendLibrary(&p, '/')
			for _, r := range query {
				sendLibrary(&p, r)
			}
			hits := p.browser.helpSearch.hits
			if len(hits) == 0 || hits[0].page != 1 {
				t.Fatalf("%q: %s", query, p.View().Content)
			}
			view := checkLibraryView(t, p, "キーバインド一覧")
			if query != mode && !strings.Contains(view, "Home/End 先頭/末尾") {
				t.Fatal(view)
			}
			sendLibrary(&p, tea.KeyEsc)
		}
	}
}
