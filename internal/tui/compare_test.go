package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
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
	if !strings.Contains(view, "Muted") || !strings.Contains(view, "› A") || strings.Contains(view, "\x1b[2J") || strings.Count(view, "\n") != 9 {
		t.Fatal(view)
	}
	for _, line := range strings.Split(view, "\n") {
		if ansi.StringWidth(line) > 38 {
			t.Fatal(line)
		}
	}
	key('c')
	send(tea.KeyPressMsg{Code: 'c', IsRepeat: true})
	if !c.Second.Load() || !mono.Muted() || !strings.Contains(p.View().Content, "› B") {
		t.Fatal("silent selection")
	}
	key('u')
	if c.Generation.Load() != 1 || mono.Muted() {
		t.Fatal("start")
	}
	key('u')
	key('c')
	for _, k := range "abtk" {
		key(k)
	}
	key(tea.KeyUp)
	key(tea.KeyLeft)
	if c.Generation.Load() != 1 || c.Second.Load() || p.input != 0 || p.output != -19 || p.memoryB || mono.Bypassed() || p.tuning() || p.clicking {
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

func TestComparisonNames(t *testing.T) {
	prefix := strings.Repeat("ギター", 20)
	for _, paths := range [][2]string{
		{prefix + "/clean/amp.nam", prefix + "/drive/amp.nam"},
		{prefix + "1.nam", prefix + "2.nam"},
	} {
		got := comparisonNames(paths, 31)
		if got[0] == got[1] || ansi.StringWidth(got[0]) > 31 || ansi.StringWidth(got[1]) > 31 {
			t.Fatal(got)
		}
	}
}

func TestComparisonRestartDuringGainRamp(t *testing.T) {
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "", config.Preset{OutputDB: -18})
	p.comparison, p.outputSelected = &Comparison{}, true
	p.width, p.height = 38, 10
	key := func(k rune) { m, _ := p.Update(tea.KeyPressMsg{Code: k}); p = m.(panel) }
	sample := func() float32 {
		x := []float32{1}
		if !mono.Process(x, x) {
			t.Fatal("DSP fault")
		}
		return x[0]
	}
	key('u')
	before := sample()
	key('0')
	if _, out := mono.GainTargets(); out != -18 {
		t.Fatal("unconfirmed gain", out)
	}
	panelView(t, p, "Press 0 again", "OUTPUT", "q Quit")
	key('0')
	if x := sample(); x <= before || x >= 1 {
		t.Fatal("expected gain ramp", x)
	}
	key('m')
	key('c')
	key('u')
	if x := sample(); x != 1 || p.comparison.Generation.Load() != 2 {
		t.Fatal("stale gain on restart", x)
	}
}

func TestComparisonMatchPanel(t *testing.T) {
	var mono dsp.Mono
	c := &Comparison{Factors: [2]int{4, 1}, Extended: true, Matched: true, MatchDB: [2]float64{0, -6.02}}
	p := newPanel(&mono.Controls, "", config.Preset{})
	p.comparison = c
	p.width, p.height = 38, 10
	panelView(t, p, "› A 4x", "B 1x", "u From start", "soft", "RMS trim 0.0 dB")
	sendLibrary(&p, 'u')
	c.Second.Store(true)
	c.Frame.Store(120000)
	panelView(t, p, "› B 1x", "chord", "RMS trim -6.0 dB")
	sendLibrary(&p, 'm')
	if strings.Contains(panelView(t, p, "u From start", "0.00", "soft"), "2.50") {
		t.Fatal("stale playhead")
	}
}

func TestComparisonResetGuard(t *testing.T) {
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "", config.Preset{OutputDB: -18})
	p.width, p.height = 38, 10
	p.comparison, p.outputSelected = &Comparison{Matched: true, Names: [2]string{"4x test", "1x test"}}, true
	sendLibrary(&p, 'u')
	p.held.Output = 1
	sendLibrary(&p, '0')
	applyPackMessage(&p, tea.KeyPressMsg{Code: '0', IsRepeat: true})
	panelView(t, p, "Press 0 again", "CLIP", "m Mute")
	sendLibrary(&p, 'c')
	sendLibrary(&p, '0')
	if p.output != -18 {
		t.Fatal("selection or repeat confirmed reset")
	}
	sendLibrary(&p, 'm')
	sendLibrary(&p, '0')
	if !p.muted || p.output != 0 {
		t.Fatal("muted reset blocked")
	}
}

func TestReampBlind(t *testing.T) {
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "", config.Preset{})
	c := &Comparison{Names: [2]string{"clean.json", "lead.json"}, LoopFrames: 48000 * 30, Loudness: true, Blind: true, MatchDB: [2]float64{-6, 0}}
	p.comparison = c
	send := func(msg tea.Msg) { m, _ := p.Update(msg); p = m.(panel) }
	send(tea.WindowSizeMsg{Width: 38, Height: 10})
	for range 2 {
		view := p.View().Content
		if strings.Contains(view, ".json") || strings.Contains(view, "-6.0 dB") || !strings.Contains(view, "Enter Reveal") || !strings.Contains(view, "30.00 s") {
			t.Fatal(view)
		}
		send(tea.KeyPressMsg{Code: 'c'})
	}
	send(tea.KeyPressMsg{Code: tea.KeyEnter})
	view := p.View().Content
	if !strings.Contains(view, "clean.json") || !strings.Contains(view, "lead.json") || !strings.Contains(view, "-6.0 dB") || !mono.Muted() {
		t.Fatal(view)
	}
}
