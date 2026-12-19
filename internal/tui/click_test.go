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
	if p.clicking || !m.Muted() || !strings.Contains(p.View().Content, "u then k Click/d Drums 120 BPM") {
		t.Fatal(p.View())
	}
	for range 300 {
		key(']')
	}
	if p.click.BPM != 240 {
		t.Fatal(p.click.BPM)
	}
	for range 300 {
		key('[')
	}
	if p.click.BPM != 40 {
		t.Fatal(p.click.BPM)
	}
	key('u')
	for _, stop := range []tea.Msg{tea.KeyPressMsg{Code: 'm'}, tea.WindowSizeMsg{Width: 37, Height: 10}, tea.KeyPressMsg{Code: 't'}, tea.KeyPressMsg{Code: 'k'}} {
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
		send(tea.BlurMsg{})
		m.Process(out[:], nil)
		if !p.clicking || out[0] == 0 {
			t.Fatal("background click stopped")
		}
		send(tea.FocusMsg{})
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
	check("[ Slower ] Faster")
	check(", Vol- . Vol+")
	key('?')
	check("u Unmute then k")
	check("[ Slower   ] Faster")
	check(", Quieter  . Louder")
	check("auto-save on exit")
	key('?')
	key('k')
	check("u then k")
	check("[ Slower ] Faster")
	check(", Vol- . Vol+")
	key('u')
	key('k')
	check("Click ON")
	var block [240]float32
	m.Process(block[:], nil)
	check("Beat 1/4")
	check("[ Slower ] Faster")
	check(", Vol- . Vol+")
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

func TestClickVolume(t *testing.T) {
	var m dsp.Mono
	m.SetGains(3, -18)
	p := newPanel(&m.Controls, "Amp", config.Preset{InputDB: 3, OutputDB: -18})
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	p.width, p.height = 38, 10
	key := func(k rune) { next, _ := p.Update(tea.KeyPressMsg{Code: k}); p = next.(panel) }
	check := func(label string) {
		t.Helper()
		if view := ansi.Strip(p.View().Content); !strings.Contains(view, label) {
			t.Fatal(label, view)
		}
		if in, out := m.GainTargets(); in != 3 || out != -18 || p.click.BPM != 120 {
			t.Fatal(in, out, p.click.BPM)
		}
	}
	check("-18dB")
	for range 80 {
		key(',')
	}
	check("-60dB")
	if !m.Muted() || p.clicking {
		t.Fatal("volume started playback")
	}
	for range 40 {
		key('.')
	}
	key('u')
	key('k')
	var out [240]float32
	m.Process(out[:], nil)
	if out[0] != float32(.032)*float32(.1) {
		t.Fatal(out[0])
	}
	for range 80 {
		key('.')
	}
	check("+12dB")
	check("Beat 1/4")
	m.Process(out[:], nil)
	if out[0] != 0 {
		t.Fatal("volume restarted beat")
	}
	key('m')
	check("+12dB")
}

func TestRockPanel(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{OutputDB: -18})
	p.width, p.height = 38, 10
	send := func(msg tea.Msg) { v, _ := p.Update(msg); p = v.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	key('u')
	key('d')
	if p.clicking {
		t.Fatal("riff")
	}
	key('m')
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	key('d')
	panelView(t, p, "u then k Click/d Drums 120 BPM", "-18dB")
	if p.clicking || !m.Muted() {
		t.Fatal("muted")
	}
	key('u')
	key('k')
	key('d')
	send(tea.KeyPressMsg{Code: 'd', IsRepeat: true})
	var buf [256]float32
	m.Process(buf[:], nil)
	panelView(t, p, "d Drums ON 120 BPM", "Beat 1/4", "-18dB")
	if buf == [256]float32{} {
		t.Fatal("silent drums")
	}
	key(']')
	key(',')
	send(tea.BlurMsg{})
	panelView(t, p, "d Drums ON 121 BPM", "-19dB")
	send(tea.FocusMsg{})
	key('k')
	if m.ClickBeat() != 0 {
		t.Fatal("stale beat")
	}
	panelView(t, p, "k Click ON 121 BPM")
	key('d')
	key('d')
	m.Process(buf[:], nil)
	if p.clicking || buf != [256]float32{} {
		t.Fatal("drums did not stop")
	}
	key('d')
	key('t')
	key('t')
	if p.clicking {
		t.Fatal("tuner")
	}
}
