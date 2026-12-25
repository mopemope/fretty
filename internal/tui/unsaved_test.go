package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestDemoUnsaved(t *testing.T) {
	for _, w := range []int{38, 80} {
		p := newDemo()
		p.width, p.height = w, 10
		keys := func(ks ...rune) {
			for _, k := range ks {
				sendLibrary(&p, k)
			}
		}
		check := func(dirty bool) {
			t.Helper()
			panelView(t, p, "Muted", "u Unmute", "POST")
			checkUnsaved(t, p, dirty)
		}
		check(false)
		keys('3', tea.KeyRight)
		check(true)
		keys('o')
		panelView(t, p, "Unsaved", "Esc Back")
		keys(tea.KeyEsc, tea.KeyLeft)
		check(false)
		keys('1', tea.KeyEnter)
		check(true)
		keys(tea.KeyEnter, tea.KeyUp, '7')
		check(true)
		keys('7')
		check(false)
		keys('x', tea.KeyRight)
		check(true)
		keys(tea.KeyLeft, tea.KeyEsc)
		check(false)
		keys('p', ']')
		check(true)
		keys('p', '[')
		check(false)
		keys('c', tea.KeyDown, tea.KeyEnter)
		check(true)
		keys('s', tea.KeyEsc)
		check(true)
		keys('s', 'y')
		check(false)
		keys(tea.KeyRight)
		check(true)
		keys('o', tea.KeyEnter)
		panelView(t, p, "Unsaved changes", "s Save", "d Discard", "Esc Cancel")
		keys('d')
		check(false)
		keys(tea.KeyLeft)
		check(true)
		keys(tea.KeyEnter, tea.KeyDelete)
		panelView(t, p, "Unsaved", "Esc Cancel")
		keys(tea.KeyEsc, tea.KeyEsc)
		check(true)
		keys('s', 'A', tea.KeyEnter)
		check(false)
		keys(tea.KeyRight, 's', 'A', tea.KeyEnter)
		panelView(t, p, "already exists")
		keys(tea.KeyEsc)
		check(true)
	}
}

func checkUnsaved(t *testing.T, p panel, want bool) {
	t.Helper()
	v := panelView(t, p, "m Mute")
	if strings.Contains(v, "Unsaved") != want {
		t.Fatalf("want unsaved=%v\n%s", want, v)
	}
}

func TestAmpUnsaved(t *testing.T) {
	p, _ := testLibrary(t)
	p.browser = nil
	p.attachAmp(&AmpPort{Dir: t.TempDir(), RigDir: t.TempDir()})
	for _, width := range []int{38, 80} {
		p.width = width
		key := func(k rune) { sendLibrary(&p, k) }
		checkUnsaved(t, p, false)
		key('b')
		key('r')
		key('u')
		key('m')
		checkUnsaved(t, p, false)
		key(tea.KeyRight)
		checkUnsaved(t, p, true)
		panelView(t, p, "Dry BYPASS", "u Unmute")
		key('e')
		for range 4 {
			panelView(t, p, "Dry BYPASS", "Muted", "Unsaved", "Esc Back")
			key('e')
		}
		key('a')
		checkUnsaved(t, p, true)
		key('a')
		key('b')
		deliverAmp(t, &p, sendLibrary(&p, 'o'))
		panelView(t, p, "Unsaved · Confirm before load", "Esc Back")
		if width == 80 {
			panelView(t, p, "Loaded: * original")
		}
		key(tea.KeyEsc)
		checkUnsaved(t, p, true)
		key(tea.KeyLeft)
		checkUnsaved(t, p, false)
		key('e')
		key(tea.KeyRight)
		checkUnsaved(t, p, true)
		key(tea.KeyLeft)
		key(tea.KeyEsc)
		checkUnsaved(t, p, false)
	}
}

func TestUnsavedLiveCandidate(t *testing.T) {
	p := aiPanel(t)
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, 'w')
	panelView(t, p, "AI edited 2/2", "Unsaved")
	sendLibrary(&p, tea.KeyLeft)
	checkUnsaved(t, p, false)
}
