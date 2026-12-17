package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestLibraryPageKeys(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir := t.TempDir()
	for i := range 37 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%02d.nam", i)), []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	p := openOfflineLibrary(t, dir)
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
