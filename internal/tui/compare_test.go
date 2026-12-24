package tui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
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

func TestProfileBlindVote(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "", config.Preset{})
	p.width, p.height = 38, 10
	c := &Comparison{Names: [2]string{"first.json", "second.json"}, LoopFrames: 48000, Loudness: true, Blind: true, VoteA: library.ToneVote{1, -1, 0, 0}}
	p.comparison = c
	sendLibrary(&p, 'f')
	panelView(t, p, "Play A and B first")
	c.Heard[0].Store(ProfileFrames)
	c.Heard[1].Store(ProfileFrames)
	panelView(t, p, "f Prefer", "Enter Reveal")
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'c')
	sendLibrary(&p, 'f')
	if !p.muted || !mono.Muted() || strings.Contains(panelView(t, p, "Save B to profile"), ".json") {
		t.Fatal("leak or unmuted")
	}
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	sendLibrary(&p, 'y')
	if c.Revealed || c.confirmVote {
		t.Fatal("stale confirmation")
	}
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'n')
	if v, err := library.ReadToneProfile(); err != nil || v.Count != 0 {
		t.Fatal(v, err)
	}
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'c')
	sendLibrary(&p, 'y')
	panelView(t, p, "Saved B", "second.json")
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'y')
	if v, err := library.ReadToneProfile(); err != nil || v.Count != 1 || v.Low.Lower != 1 || v.Middle.Higher != 1 {
		t.Fatal(v, err)
	}
}

func TestProfileSaveGuards(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "", config.Preset{})
	p.width, p.height = 38, 10
	c := &Comparison{Names: [2]string{"first.json", "second.json"}, LoopFrames: 48000, VoteA: library.ToneVote{-1, 1, 0, 0}}
	p.comparison = c
	c.Heard[0].Store(ProfileFrames)
	c.Heard[1].Store(ProfileFrames)
	for _, mode := range [][3]bool{{true, false, false}, {false, true, false}, {true, true, true}} {
		c.Blind, c.Loudness, c.Revealed = mode[0], mode[1], mode[2]
		sendLibrary(&p, 'f')
		if c.confirmVote {
			t.Fatal("voting outside matched blind session")
		}
	}
	c.Revealed = false
	if err := os.WriteFile(filepath.Join(dir, "fretty"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'y')
	if c.Revealed || strings.Contains(panelView(t, p, "Not saved"), ".json") {
		t.Fatal("failed save revealed names")
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	sendLibrary(&p, 'f')
	sendLibrary(&p, 'y')
	panelView(t, p, "Saved A")
	if v, err := library.ReadToneProfile(); err != nil || v.Count != 1 || v.Low.Lower != 1 {
		t.Fatal(v, err)
	}
}
