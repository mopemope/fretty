package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestAmpKnobEdits(t *testing.T) {
	p, _ := testLibrary(t)
	p.width, p.height = 80, 24
	before := p.controls.Settings()
	for _, k := range []rune{'1', tea.KeyEnter, tea.KeyLeft, '2', tea.KeyRight, '3', tea.KeyLeft, '4', tea.KeyRight} {
		sendLibrary(&p, k)
	}
	want := before
	want.Gate.Enabled = true
	want.Gate.Threshold--
	want.Master.Bass++
	want.Master.Middle--
	want.Master.Treble++
	if p.controls.Settings() != want || !p.controls.Muted() || p.page != 0 {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "› 4 TREBLE", "+1 dB")
	sendLibrary(&p, '0')
	want.Master.Treble = 0
	sendLibrary(&p, tea.KeyDown)
	sendLibrary(&p, tea.KeyLeft)
	if p.controls.Settings() != want || p.output != -1 {
		t.Fatal(p.View().Content)
	}
}

func TestDemoKnobEdits(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	sendLibrary(&p, '2')
	for range 25 {
		sendLibrary(&p, tea.KeyRight)
	}
	panelView(t, p, "› 2 BASS", "+15 dB", "AMP  /  NAM", "──▶")
	sendLibrary(&p, '1')
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "OFF")
	sendLibrary(&p, '?')
	sendLibrary(&p, '4')
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyEnter)
	for range 110 {
		sendLibrary(&p, tea.KeyLeft)
	}
	panelView(t, p, "› 1 GATE", "-100 dB")
	for _, p.width = range []int{38, 55, 56, 60, 80} {
		for p.height = 10; p.height <= 26; p.height++ {
			view := ansi.Strip(panelView(t, p, "GATE", "-100", "Muted", "q Quit"))
			if strings.Contains(view, "› INPUT") || strings.Contains(view, "› OUTPUT") {
				t.Fatal(view)
			}
		}
	}
	sendLibrary(&p, 'o')
	sendLibrary(&p, tea.KeyEnd)
	sendLibrary(&p, tea.KeyUp)
	sendLibrary(&p, tea.KeyEnter)
	sendLibrary(&p, 'd')
	panelView(t, p, "Pearl 22", "-60 dB")
	if !p.muted || p.input != 0 || p.output != 0 || p.rig != nil {
		t.Fatal(p.View().Content)
	}
}

func TestKnobBypassAndRepeat(t *testing.T) {
	p, _ := testLibrary(t)
	before := p.controls.Settings()
	sendLibrary(&p, '1')
	next, _ := p.Update(tea.KeyPressMsg{Code: tea.KeyEnter, IsRepeat: true})
	p = next.(panel)
	sendLibrary(&p, 'b')
	sendLibrary(&p, '3')
	sendLibrary(&p, tea.KeyRight)
	if p.controls.Settings() != before || p.input != 1 || p.knob != 0 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'b')
	sendLibrary(&p, '2')
	sendLibrary(&p, tea.KeyTab)
	panelView(t, p, "› OUTPUT")
}

func TestDialRotation(t *testing.T) {
	if dial(0) == dial(.5) || dial(.5) == dial(1) || dial(0) == dial(1) {
		t.Fatal("dial pointer did not move")
	}
}

func TestSingleNAMKnobs(t *testing.T) {
	const path = "../nam/testdata/synthetic.nam"
	m, err := dsp.LoadSessionNAM(path, "", true)
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "synthetic.nam", config.Preset{ModelFile: path})
	p.width, p.height = 80, 24
	p.amp = &AmpPort{}
	panelView(t, p, "o Tones", "Input → NAM → Output", "1 GATE", "OFF -55 dB", "2 BASS", "3 MIDDLE", "4 TREBLE")
	want := m.Settings()
	for _, key := range []rune{'1', tea.KeyEnter, tea.KeyRight, '2', tea.KeyLeft, '3', tea.KeyRight, '4', tea.KeyLeft, 'e'} {
		sendLibrary(&p, key)
	}
	want.Gate.Enabled = true
	want.Gate.Threshold++
	want.Master.Bass--
	want.Master.Middle++
	want.Master.Treble--
	if m.Settings() != want || p.page != 0 || p.rig != nil || !m.Muted() {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'b')
	if strings.Contains(panelView(t, p, "Dry BYPASS"), "1 GATE") {
		t.Fatal("bypassed controls")
	}
	sendLibrary(&p, 'b')
	panelView(t, p, "-54 dB", "1 GATE")
}
