package tui

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/tuner"
)

func TestPanelTuner(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, strings.Repeat("音", 80), config.Preset{ModelFile: "a"})
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	size := tea.WindowSizeMsg{Width: 38, Height: 10}
	send(size)
	key('t')
	if strings.Contains(p.View().Content, "[t]") || m.Generation() != 0 {
		t.Fatal("unavailable")
	}
	var result tuner.Reading
	p.latest = func() tuner.Reading { return result }
	for _, manual := range []bool{false, true} {
		if manual {
			key('b')
		}
		key('t')
		key('b')
		send(tea.KeyPressMsg{Code: 't', IsRepeat: true})
		check := func(want string) {
			t.Helper()
			view := p.View().Content
			lines := strings.Split(view, "\n")
			if len(lines) != 10 || !strings.Contains(view, want) || !strings.Contains(view, "TUNER / DRY") || !strings.Contains(view, "MUTED") || m.Bypassed() != manual {
				t.Fatal(view)
			}
			for _, l := range lines {
				if ansi.StringWidth(l) > 38 {
					t.Fatal(l)
				}
			}
		}
		check("1弦ずつ弾いてください")
		m.PublishPeaks(dsp.Peaks{Input: 1, Output: 1})
		result = tuner.Reading{Generation: m.Generation(), At: time.Now(), Pitch: tuner.Pitch{Note: "F#6", Hz: 1399.99, Cents: -49.9}}
		send(meterTick{})
		check("F#6")
		check("CLIP")
		result.At = time.Now().Add(-250 * time.Millisecond)
		send(meterTick{})
		check("1弦ずつ")
		result.At = time.Now()
		send(meterTick{})
		check("F#6")
		key('t')
		key('t')
		send(meterTick{})
		check("1弦ずつ")
		result.Generation = m.Generation()
		send(meterTick{})
		check("F#6")
		result.Pitch = tuner.Pitch{}
		send(meterTick{})
		check("1弦ずつ")
		for _, msg := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}} {
			key('u')
			send(msg)
			key('t')
			key('u')
			send(tea.FocusMsg{})
			send(size)
			check("MUTED")
		}
		key('u')
		key('m')
		key('t')
		if m.Generation()%2 != 0 || m.Bypassed() != manual || !p.muted {
			t.Fatal(p)
		}
	}
}

func TestTunerRows(t *testing.T) {
	for c, want := range map[float64]string{-3.1: "低い", -3: "OK", 3: "OK", 3.1: "高い"} {
		value := tunerHint(c)
		if !strings.Contains(value, want) {
			t.Error(value)
		}
	}
	p := newDemo()
	p.width, p.height = 38, 10
	next, _ := p.Update(tea.KeyPressMsg{Code: 't'})
	if strings.Contains(next.View().Content, "[t]") || p.controls.Generation() != 0 {
		t.Fatal("demo")
	}
}

func TestTunerExpiryBetweenTicks(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var m dsp.Mono
		p := newPanel(&m.Controls, "BYPASS", config.Preset{})
		p.width, p.height = 38, 10
		send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
		var result tuner.Reading
		p.latest = func() tuner.Reading { return result }
		send(tea.KeyPressMsg{Code: 't'})
		result = tuner.Reading{Generation: m.Generation(), At: time.Now(), Pitch: tuner.Pitch{Note: "A4", Hz: 440}}
		time.Sleep(240 * time.Millisecond)
		send(meterTick{})
		if !strings.Contains(p.View().Content, "A4") {
			t.Fatal("missing pitch")
		}
		time.Sleep(10 * time.Millisecond)
		// A key can trigger a redraw before another meter tick arrives.
		send(tea.KeyPressMsg{Code: 'u'})
		view := p.View().Content
		if strings.Contains(view, "A4") || !strings.Contains(view, "1弦ずつ") || !strings.Contains(view, "ON AIR") {
			t.Fatal(view)
		}
	})
}

func TestTunerTargets(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{InputDB: -12, OutputDB: -6})
	p.width, p.height = 38, 10
	var pitch tuner.Pitch
	p.latest = func() tuner.Reading { return tuner.Reading{Generation: m.Generation(), At: time.Now(), Pitch: pitch} }
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	check := func(want ...string) {
		t.Helper()
		send(meterTick{})
		view := ansi.Strip(p.View().Content)
		for _, word := range want {
			if !strings.Contains(view, word) {
				t.Fatalf("missing %q\n%s", word, view)
			}
		}
		if strings.Contains(view, "MODEL") || strings.Count(view, "\n") >= p.height {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > p.width-1 {
				t.Fatal(line)
			}
		}
	}
	key('t')
	for i, hz := range []float64{329.628, 246.942, 195.998, 146.832, 110, 82.407, 73.416} {
		key([]rune("123456d")[i])
		pitch = tuner.Pitch{Note: []string{"E4", "B3", "G3", "D3", "A2", "E2", "D2"}[i], Hz: hz}
		check("OK", "─●─")
	}
	key('6')
	check("6弦  E2", "D2", "-200.0", "音を上げる", "− ●")
	pitch = tuner.Pitch{Note: "E2", Hz: 82.407}
	key('d')
	check("6弦  D2", "+200.0", "音を下げる", "● +")
	pitch = tuner.Pitch{Note: "F#6", Hz: 1399.99}
	for _, size := range []tea.WindowSizeMsg{{Width: 38, Height: 10}, {Width: 39, Height: 12}, {Width: 38, Height: 14}, {Width: 80, Height: 24}} {
		send(size)
		check("弦番号と目標音", "F#6", "Drop D")
		if p.height >= 14 {
			check("6:D2")
		}
	}
	pitch = tuner.Pitch{Note: "A2", Hz: 110}
	key('0')
	check("自動", "OK", "6:E2")
	key(tea.KeyDown)
	key(tea.KeyRight)
	key('6')
	key('0')
	key('t')
	send(tea.KeyPressMsg{Code: '0', IsRepeat: true})
	if p.input != -12 || p.output != -6 || p.outputSelected || !p.muted || !strings.Contains(p.View().Content, "MODEL") {
		t.Fatal(p.View().Content)
	}
	key('t')
	check("自動")
	pitch.Cents = 3.04
	check("+3.0 cents", "OK", "─●─")
	pitch.Cents = -3.06
	check("-3.1 cents", "音を上げる")
	key('6')
	key('t')
	key('t')
	check("自動")
}
