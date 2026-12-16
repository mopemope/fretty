package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestPanel(t *testing.T) {
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "Princeton\x1b[2J\n"+strings.Repeat("音", 80))
	send := func(msg tea.Msg) tea.Cmd {
		next, cmd := p.Update(msg)
		p = next.(panel)
		return cmd
	}
	key := func(code rune) tea.Cmd { return send(tea.KeyPressMsg{Code: code}) }
	check := func(want float32) {
		t.Helper()
		buf := []float32{1}
		if !mono.Process(buf, buf) || buf[0] != want {
			t.Fatalf("sample %v, want %v", buf, want)
		}
	}
	size := tea.WindowSizeMsg{Width: 38, Height: 10}
	send(size)
	view := p.View().Content
	if !strings.Contains(view, "MUTED") || !strings.Contains(view, "Princeton�[2J�") || !strings.Contains(view, "…") {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > size.Width {
			t.Fatal(line)
		}
	}
	check(0)
	send(tea.KeyPressMsg{Code: 'u', IsRepeat: true})
	check(0)
	for range 20 {
		key(tea.KeyLeft)
	}
	key(tea.KeyTab)
	for range 20 {
		key(tea.KeyLeft)
	}
	key('u')
	if !strings.Contains(p.View().Content, "ON AIR") {
		t.Fatal(p.View())
	}
	check(float32(.1) * float32(.1))
	key('0')
	check(.1)
	key(tea.KeyUp)
	key('0')
	check(1)
	key('m')
	check(0)
	key('u')
	send(tea.BlurMsg{})
	key('u')
	check(0)
	send(tea.FocusMsg{})
	check(0)
	key('u')
	send(tea.WindowSizeMsg{Width: 37, Height: 10})
	key('u')
	check(0)
	send(size)
	check(0)
	for range 80 {
		key(tea.KeyRight)
	}
	key(tea.KeyDown)
	for range 80 {
		key(tea.KeyLeft)
	}
	if p.input != 12 || p.output != -60 {
		t.Fatal(p)
	}
	key('u')
	if key('q') == nil {
		t.Fatal("missing quit command")
	}
	key('u')
	check(0)
}
