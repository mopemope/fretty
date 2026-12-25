package tui

import (
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestAmpKnobEdits(t *testing.T) {
	p, _ := testLibrary(t)
	p.width, p.height = 80, 24
	before := p.controls.Settings()
	for _, k := range []rune{'1', tea.KeyEnter, tea.KeyLeft, '3', tea.KeyRight, '4', tea.KeyLeft, '5', tea.KeyRight} {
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
	panelView(t, p, "› 5 TREBLE", "+1 dB")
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
	sendLibrary(&p, '3')
	for range 25 {
		sendLibrary(&p, tea.KeyRight)
	}
	panelView(t, p, "› 3 BASS", "+15 dB", "AMP  /  NAM", "──▶")
	sendLibrary(&p, '1')
	sendLibrary(&p, tea.KeyEnter)
	panelView(t, p, "OFF")
	sendLibrary(&p, '?')
	sendLibrary(&p, '5')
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
	sendLibrary(&p, '4')
	sendLibrary(&p, tea.KeyRight)
	if p.controls.Settings() != before || p.input != 1 || p.knob != 0 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'b')
	sendLibrary(&p, '3')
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
	panelView(t, p, "o Tones", "Input → NAM → Output", "1 GATE", "OFF -55 dB", "2 GAIN", "3 BASS", "4 MIDDLE", "5 TREBLE")
	want := m.Settings()
	for _, key := range []rune{'1', tea.KeyEnter, tea.KeyRight, '3', tea.KeyLeft, '4', tea.KeyRight, '5', tea.KeyLeft, 'e'} {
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

func TestKnobCache(t *testing.T) {
	p := newDemo()
	check := func(w int, full bool) {
		t.Helper()
		cold := p
		cold.knobCache = nil
		want := cold.knobStrip(w, full)
		got := p.knobStrip(w, full)
		if !slices.Equal(got, want) || &got[0] != &p.knobStrip(w, full)[0] {
			t.Fatal(w, full, got, want)
		}
	}
	check(68, true)
	p.knob = 3
	check(68, true)
	p.demoKnobs.db[1]++
	check(68, true)
	p.demoKnobs.enabled = !p.demoKnobs.enabled
	check(68, true)
	check(54, true)
	check(54, false)
	check(45, false)
}

func BenchmarkPanelMeterView(b *testing.B) {
	p := newDemo()
	p.width, p.height = 120, 40
	b.ReportAllocs()
	for b.Loop() {
		p.View()
	}
}

func TestAmpKnobShortcutOrder(t *testing.T) {
	p := newDemo()
	p.width, p.height = 112, 28
	row := ansi.Strip(p.View().Content)
	for i, label := range []string{"1 GATE", "2 GAIN", "3 BASS", "4 MIDDLE", "5 TREBLE"} {
		var ok bool
		_, row, ok = strings.Cut(row, label)
		if !ok {
			t.Fatalf("missing or out of order: %s", label)
		}
		sendLibrary(&p, '1'+rune(i))
		panelView(t, p, "› "+label)
		if i >= 2 {
			state := p.ampState()
			if got := p.numberTarget(&state).name; got != label[2:]+" dB" {
				t.Fatalf("%s selected %s", label, got)
			}
		}
	}
}
