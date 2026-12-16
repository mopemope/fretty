package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestComparisonPanel(t *testing.T) {
	var mono dsp.Mono
	c := &Comparison{Names: [2]string{"a.nam", "b\n\x1b[2J.nam"}}
	p := newPanel(&mono.Controls, "", config.Preset{OutputDB: -18})
	p.comparison, p.outputSelected = c, true
	send := func(msg tea.Msg) { m, _ := p.Update(msg); p = m.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	size := tea.WindowSizeMsg{Width: 38, Height: 10}
	send(size)
	view := p.View().Content
	if !strings.Contains(view, "MUTED") || !strings.Contains(view, "› 1") || strings.Contains(view, "\x1b[2J") || strings.Count(view, "\n") != 9 {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > 38 {
			t.Fatal(line)
		}
	}
	key('c')
	send(tea.KeyPressMsg{Code: 'c', IsRepeat: true})
	if !c.Second.Load() || !mono.Muted() || !strings.Contains(p.View().Content, "› 2") {
		t.Fatal("silent selection")
	}
	key('u')
	if !c.Restart.Swap(false) || mono.Muted() {
		t.Fatal("start")
	}
	key('u')
	key('c')
	for _, k := range "abtk" {
		key(k)
	}
	key(tea.KeyUp)
	key(tea.KeyLeft)
	if c.Restart.Load() || c.Second.Load() || p.input != 0 || p.output != -19 || p.memoryB || mono.Bypassed() || p.tuning() || p.clicking {
		t.Fatal("controls crossed")
	}
	send(tea.BlurMsg{})
	key('u')
	send(tea.FocusMsg{})
	if !mono.Muted() {
		t.Fatal("focus resumed")
	}
	key('u')
	send(tea.WindowSizeMsg{Width: 10, Height: 2})
	send(size)
	if !mono.Muted() {
		t.Fatal("resize resumed")
	}
	key('u')
	key('q')
	if !mono.Muted() || !p.quitting {
		t.Fatal("quit")
	}
}
