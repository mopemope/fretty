package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/tuner"
)

func TestClickPanel(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{ModelFile: "amp"})
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	size := tea.WindowSizeMsg{Width: 38, Height: 10}
	send(size)
	key('u')
	key('k')
	if p.clicking || strings.Contains(p.View().Content, "BPM") {
		t.Fatal("riff")
	}
	key('m')
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	key('k')
	if p.clicking || !m.Muted() || !strings.Contains(p.View().Content, "OFF 120 BPM") {
		t.Fatal(p.View())
	}
	for range 300 {
		key(']')
	}
	if p.bpm != 240 {
		t.Fatal(p.bpm)
	}
	for range 300 {
		key('[')
	}
	if p.bpm != 40 {
		t.Fatal(p.bpm)
	}
	key('u')
	for _, stop := range []tea.Msg{tea.KeyPressMsg{Code: 'm'}, tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}, tea.KeyPressMsg{Code: 't'}, tea.KeyPressMsg{Code: 'k'}} {
		key('k')
		send(tea.KeyPressMsg{Code: 'k', IsRepeat: true})
		key(']')
		var out [1]float32
		m.Process(out[:], nil)
		if !p.clicking || out[0] == 0 {
			t.Fatal(p)
		}
		lines := strings.Split(p.View().Content, "\n")
		if len(lines) != 10 {
			t.Fatal(lines)
		}
		for _, l := range lines {
			if ansi.StringWidth(l) > 38 {
				t.Fatal(l)
			}
		}
		send(stop)
		m.Process(out[:], nil)
		if p.clicking || out[0] != 0 {
			t.Fatal("click tail", stop, out)
		}
		if p.tuning() {
			key('k')
			key('t')
		}
		send(tea.FocusMsg{})
		send(size)
		key('u')
		m.Process(out[:], nil)
		if p.clicking || out[0] != 0 {
			t.Fatal("automatic restart", stop)
		}
	}
}

func TestClickFeedback(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{ModelFile: "amp"})
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	p.amp = &AmpPort{}
	p.width, p.height = 38, 10
	key := func(k rune) { next, _ := p.Update(tea.KeyPressMsg{Code: k}); p = next.(panel) }
	check := func(label string) {
		t.Helper()
		view := ansi.Strip(p.View().Content)
		if !strings.Contains(view, label) || !strings.Contains(view, "m Mute") || strings.Count(view, "\n") >= p.height {
			t.Fatal(label, view)
		}
	}
	key('?')
	check("u Unmute then k")
	check("[ ] Tempo")
	key('?')
	key('k')
	check("u then k")
	check("[ ]")
	key('u')
	key('k')
	check("Click ON")
	var block [240]float32
	m.Process(block[:], nil)
	check("Beat 1/4")
	for range 100 {
		m.Process(block[:], nil)
	}
	check("Beat 2/4")
	key(']')
	check("121 BPM")
	key('k')
	check("OFF 121 BPM")
	key('k')
	if strings.Contains(p.View().Content, "Beat 2/4") {
		t.Fatal("stale beat after restart")
	}
	m.Process(block[:], nil)
	check("Beat 1/4")
}
