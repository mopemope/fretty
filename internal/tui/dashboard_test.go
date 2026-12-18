package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestDashboard(t *testing.T) {
	p := ampPanel("")
	p.width, p.height = 80, 24
	p.hasEffects = true
	p.name = "Clean Twin"
	for _, key := range []rune{tea.KeyDown, 'b'} {
		sendLibrary(&p, key)
		view := ansi.Strip(panelView(t, p, "Clean Twin", "Muted", "u Unmute"))
		t.Log("\n" + view)
		last := -1
		for _, label := range []string{"o Tones", "MODEL", "Input →", "LEVELS", "INPUT", "PRE ", "› OUTPUT", "POST ", "KEYS", "0 Reset", "m Mute"} {
			i := strings.Index(view, label)
			if i <= last {
				t.Fatalf("missing or misplaced %q\n%s", label, view)
			}
			last = i
		}
	}
}

func TestDashboardSizes(t *testing.T) {
	p, _ := testLibrary(t)
	p.name = strings.Repeat("音🎸", 50)
	for _, p.width = range []int{38, 53, 54, 80, 132} {
		for p.height = 10; p.height <= 26; p.height++ {
			view := ansi.Strip(panelView(t, p, "Muted", "o Tones", "F11 Rigs", "音", "INPUT", "OUTPUT", "m Mute", "q Quit"))
			rows := strings.Split(view, "\n")
			if len(rows) != p.height || !strings.Contains(rows[len(rows)-1], "q Quit") || strings.Index(view, "o Tones") > strings.Index(view, "INPUT") {
				t.Fatal(view)
			}
		}
	}
	panelView(t, p, "RIG  1 of 1", "Mix 100%", "amp", "Input → Rig → Output")
	sendLibrary(&p, 'b')
	if strings.Contains(panelView(t, p, "Dry BYPASS", "Input → Dry → Output", "音"), "Mix 100%") {
		t.Fatal("bypassed stages shown as active")
	}
}

func TestTonesFooter(t *testing.T) {
	p := ampPanel(t.TempDir())
	p.width, p.height = 80, 24
	deliverAmp(t, &p, sendLibrary(&p, 'o'))
	rows := strings.Split(ansi.Strip(panelView(t, p, "[My Tones]")), "\n")
	if len(rows) != 24 || !strings.Contains(rows[22], "F5 Rescan") || !strings.Contains(rows[23], "Esc Back") {
		t.Fatal(rows)
	}
}
