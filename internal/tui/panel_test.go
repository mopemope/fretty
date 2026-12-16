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

func TestMeterDisplay(t *testing.T) {
	var controls dsp.Controls
	p := newPanel(&controls, "BYPASS")
	update := func(msg tea.Msg) string {
		t.Helper()
		next, cmd := p.Update(msg)
		if _, tick := msg.(meterTick); tick && cmd == nil {
			t.Fatal("meter refresh stopped")
		}
		p = next.(panel)
		return ansi.Strip(p.View().Content)
	}
	if p.Init() == nil {
		t.Fatal("no initial tick")
	}
	update(tea.WindowSizeMsg{Width: 38, Height: 10})
	controls.PublishPeaks(dsp.Peaks{Input: 1})
	controls.PublishPeaks(dsp.Peaks{Input: .25})
	view := update(meterTick{})
	if !strings.Contains(view, "MUTED") || !strings.Contains(view, "0.0 dBFS CLIP") || strings.Count(view, "CLIP") != 1 || !strings.Contains(view, "−∞ dBFS") {
		t.Fatal(view)
	}
	view = update(meterTick{})
	if strings.Contains(view, "█") || !strings.Contains(view, "CLIP") {
		t.Fatal(view)
	}
	controls.PublishPeaks(dsp.Peaks{Input: 2})
	update(tea.KeyPressMsg{Code: 'r'})
	view = update(meterTick{})
	if strings.Contains(view, "CLIP") || strings.Count(view, "−∞ dBFS") != 2 || !p.muted {
		t.Fatal(view)
	}
	update(tea.KeyPressMsg{Code: 'u'})
	controls.PublishPeaks(dsp.Peaks{Input: .9999, Output: 1.25})
	view = update(meterTick{})
	if strings.Count(view, "CLIP") != 1 || !strings.Contains(view, "1.9 dBFS CLIP") {
		t.Fatal(view)
	}
	controls.PublishPeaks(dsp.Peaks{Input: 1})
	view = update(meterTick{})
	if strings.Count(view, "CLIP") != 2 || strings.Count(view, "\n") != 9 {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > 38 {
			t.Fatal(line)
		}
	}
	t.Log("\n" + view)
}
