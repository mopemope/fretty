package tui

import (
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestPaneCellWidths(t *testing.T) {
	for _, s := range []string{"", "Gain", "A音色", "\x1b[31m音e\u0301🎸\x1b[0m", "👩‍💻音"} {
		for width := 0; width <= ansi.StringWidth(s)+1; width++ {
			clipped := ansi.Truncate(s, width, "…")
			want := clipped + strings.Repeat(" ", width-ansi.StringWidth(clipped)) + " │ R"
			got := joinPanes([]string{s}, []string{"R"}, width, 1)[0]
			if got != want {
				t.Fatalf("width %d: got %q want %q", width, got, want)
			}
		}
	}
}

func TestPanelFrames(t *testing.T) {
	for _, key := range []rune{0, tea.KeyEnter, 'x', 'o', 's', '?', tea.KeyF1} {
		p := newDemo()
		p.width, p.height = 80, 24
		if key != 0 {
			sendLibrary(&p, key)
		}
		view := ansi.Strip(panelView(t, p, "╭", "╮", "╰", "╯"))
		checkFrame(t, p, view)
		if key == 0 {
			panelView(t, p, "SOUND", "LEVELS", "KEYS", "├", "┤")
		}
		if key == tea.KeyEnter {
			panelView(t, p, "CHAIN")
		}
	}
}

func checkFrame(t *testing.T, p panel, view string) {
	t.Helper()
	rows := strings.Split(strings.TrimLeft(view, "\n"), "\n")
	for i, row := range rows {
		line := strings.TrimLeft(row, " ")
		if ansi.StringWidth(line) != p.contentWidth()+4 || ansi.StringWidth(row) >= p.width {
			t.Fatalf("misaligned row %d\n%s", i, view)
		}
		left, right := "│", "│"
		switch {
		case i == 0:
			left, right = "╭", "╮"
		case i == len(rows)-1:
			left, right = "╰", "╯"
		case strings.HasPrefix(line, "├"):
			left, right = "├", "┤"
		}
		if !strings.HasPrefix(line, left) || !strings.HasSuffix(line, right) {
			t.Fatal(view)
		}
	}
}

func TestFrameSections(t *testing.T) {
	p, _ := testLibrary(t)
	p.width, p.height = 80, 24
	sendLibrary(&p, 'i')
	checkFrame(t, p, ansi.Strip(panelView(t, p, "┬", " │ ", "Selected", "Draft Rig")))
	p = ampPanel("")
	p.width, p.height = 80, 24
	checkFrame(t, p, ansi.Strip(panelView(t, p, "RHYTHM", "LEVELS", "KEYS")))
	sendLibrary(&p, 't')
	checkFrame(t, p, ansi.Strip(panelView(t, p, "PITCH", "LEVELS", "TUNER")))
	sendLibrary(&p, 't')
	sendLibrary(&p, tea.KeyF10)
	checkFrame(t, p, ansi.Strip(panelView(t, p, "PATTERN", "CONTROLS")))
}

func TestFrameMinimum(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	p.held.Input = 1
	sendLibrary(&p, tea.KeyRight)
	for _, k := range []rune{0, tea.KeyEnter, tea.KeyEsc, 'x'} {
		if k != 0 {
			sendLibrary(&p, k)
		}
		view := ansi.Strip(panelView(t, p, "Muted", "Unsaved", "PRE ", "POST ", "CLIP", "q Quit"))
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) >= p.width {
				t.Fatal(view)
			}
		}
	}
}

// Remove only the frame escapes. Never strip control characters from the
// metadata under test, or terminal injection could go undetected.
var frameEdges = regexp.MustCompile(strings.Replace(regexp.QuoteMeta(border.Render("X")), "X", "[╭╮╰╯│─ ]+", 1))

func withoutFrame(s string) string {
	return frameEdges.ReplaceAllString(s, " ")
}

func TestCompactModes(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, tea.KeyF12)
	panelView(t, p, "PLAY", "Unsaved", "Muted", "u Unmute")
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, 'x')
	p.demoStages[0].Bypass = true
	for _, chain := range []bool{false, true} {
		p.stageMix.chain = chain
		for _, rows := range []int{1, 3} {
			text := ansi.Strip(strings.Join(p.stageMixLines(36, rows), " "))
			if !strings.Contains(text, "OFF") || !strings.Contains(text, "1") || !strings.Contains(text, "IN") || chain != strings.Contains(text, "CHAIN") {
				t.Fatal(text)
			}
		}
	}
	p, _ = testLibrary(t)
	sendLibrary(&p, 'e')
	panelView(t, p, "Muted", "u Unmute", "Esc Back")
	p = ampPanel("")
	sendLibrary(&p, tea.KeyF10)
	sendLibrary(&p, '1')
	view := panelView(t, p, "Esc Cancel", "Backspace", "F10 Back")
	for _, hint := range []string{"u Unmute", "Esc Back", "Tab", "±1"} {
		if strings.Contains(view, hint) {
			t.Fatal(view)
		}
	}
}
