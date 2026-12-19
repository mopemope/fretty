package tui

import (
	"math"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/tuner"
)

func TestGainMemory(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{Name: "Clean", ModelFile: "a", InputDB: -20, OutputDB: -6})
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
	key := func(k rune) { send(tea.KeyPressMsg{Code: k}) }
	size := tea.WindowSizeMsg{Width: 38, Height: 10}
	send(size)
	check := func(label string, in, out int) {
		t.Helper()
		v := p.View().Content
		if !strings.Contains(v, "GAIN "+label+"  MODEL Clean / Amp") || p.input != in || p.output != out || strings.Count(v, "\n") != 9 {
			t.Fatal(v)
		}
		for _, l := range strings.Split(v, "\n") {
			if ansi.StringWidth(l) > 38 {
				t.Fatal(l)
			}
		}
	}
	check("A", -20, -6)
	key(tea.KeyRight)
	key('b')
	key('a')
	check("B", -20, -6)
	if !p.muted || !m.Bypassed() {
		t.Fatal(p)
	}
	key(tea.KeyDown)
	key('0')
	send(tea.KeyPressMsg{Code: 'a', IsRepeat: true})
	check("B", -20, 0)
	key('u')
	var x [1]float32
	if !m.Process(x[:], []float32{1}) || x[0] != .1 {
		t.Fatal(x)
	}
	p.held.Input = 1
	key('a')
	check("A", -19, -6)
	panelView(t, p, "[A -19 dB]  B -20 dB", "[A  -6 dB]  B  +0 dB")
	if p.muted || !m.Bypassed() || p.held.Input != 1 {
		t.Fatal(p)
	}
	// Check the published pair as well as panel state.
	var samples [240]float32
	for i := range samples {
		samples[i] = 1
	}
	want := float32(math.Pow(10, -19.0/20)) * float32(math.Pow(10, -6.0/20))
	if !m.Process(samples[:], samples[:]) || samples[0] >= .1 || samples[0] <= want || samples[239] != want {
		t.Fatal(samples[0], samples[239], want)
	}
	key('t')
	key('a')
	if p.memoryB || p.input != -19 || p.output != -6 {
		t.Fatal(p)
	}
	key('t')
	send(tea.BlurMsg{})
	key('a')
	send(tea.FocusMsg{})
	check("A", -19, -6)
	send(tea.WindowSizeMsg{Width: 37, Height: 10})
	key('a')
	send(size)
	check("A", -19, -6)
	key('a')
	check("B", -20, 0)
	if !p.muted {
		t.Fatal(p)
	}
}

func TestMemoryRepeatWithoutTuner(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Riff", config.Preset{ModelFile: "amp"})
	p.width, p.height = 38, 10
	kb := p.View().KeyboardEnhancements
	if !kb.ReportEventTypes || !kb.ReportAllKeysAsEscapeCodes {
		t.Fatal("repeat reporting disabled")
	}
	for _, repeat := range []bool{false, true, true} {
		next, _ := p.Update(tea.KeyPressMsg{Code: 'a', IsRepeat: repeat})
		p = next.(panel)
		if !p.memoryB {
			t.Fatal("repeated swap")
		}
	}
}

func memoryLoop() func() {
	var m dsp.Mono
	p := newPanel(&m.Controls, "Amp", config.Preset{ModelFile: "a", InputDB: -60})
	p.input, p.output = 0, -60
	p.mute(false)
	var in, out [256]float32
	return func() { p.swapMemory(); m.Process(out[:], in[:]) }
}
func TestMemoryAllocation(t *testing.T) {
	if n := testing.AllocsPerRun(100, memoryLoop()); n != 0 {
		t.Fatal(n)
	}
}
func BenchmarkMemory(b *testing.B) {
	run := memoryLoop()
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}

func TestDemoGainMemory(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	key := func(k rune) { sendLibrary(&p, k) }
	check := func(in, out string) {
		t.Helper()
		for _, size := range [][2]int{{38, 10}, {80, 24}} {
			p.width, p.height = size[0], size[1]
			view := ansi.Strip(panelView(t, p, in, out))
			if strings.Contains(view, "b Bypass") {
				t.Fatal(view)
			}
		}
	}
	check("[A  +0 dB]  B  +0 dB", "› INPUT")
	panelView(t, p, "a Switch A/B")
	key('?')
	panelView(t, p, "Rigs save both pairs", "Only INPUT and OUTPUT switch.")
	key('?')
	key('a')
	key(tea.KeyDown)
	for range 20 {
		key(tea.KeyLeft)
	}
	check("A  +0 dB  [B  +0 dB]", "A  +0 dB  [B -20 dB]")
	key('u')
	for _, ratio := range []float32{.1, 1, .1} {
		p.demoTick()
		v := p.controls.TakePeaks()
		if v.Input <= 0 || v.Output != v.Input*ratio {
			t.Fatal(v, ratio)
		}
		key('a')
	}
	check("[A  +0 dB]  B  +0 dB", "[A  +0 dB]  B -20 dB")
	if !p.View().KeyboardEnhancements.ReportEventTypes {
		t.Fatal("no repeat reporting")
	}
	key('a')
	key('o')
	key(tea.KeyEnter)
	key('d')
	check("[A -20 dB]  B -20 dB", "Muted")
	checkUnsaved(t, p, false)
}

func TestUnsavedOtherGain(t *testing.T) {
	rig, _ := testLibrary(t)
	rig.browser = nil
	rig.attachAmp(&AmpPort{RigDir: t.TempDir()})
	for _, p := range []panel{rig, newDemo()} {
		p.width, p.height = 80, 24
		key := func(k rune) { sendLibrary(&p, k) }
		checkUnsaved(t, p, false)
		key('a')
		checkUnsaved(t, p, true)
		key(tea.KeyRight)
		key('a')
		checkUnsaved(t, p, true)
		key('a')
		key(tea.KeyLeft)
		key('a')
		checkUnsaved(t, p, false)
	}
}
