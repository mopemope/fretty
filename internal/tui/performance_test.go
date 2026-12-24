package tui

import (
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
	"strings"
	"testing"
	"time"
)

func commandKey(p *panel, k rune) tea.Cmd {
	return applyPackMessage(p, tea.KeyPressMsg{Code: k, Mod: tea.ModCtrl})
}

func TestPerformanceReturnAndHelp(t *testing.T) {
	for _, k := range []rune{'1', tea.KeyEnter, 'x'} {
		p := dirtyAmp(t)
		p.width, p.height = 120, 32
		showKeys(&p, tea.KeyF12, k)
		panelView(t, p, "F12 Play")
		sendLibrary(&p, tea.KeyF12)
		panelView(t, p, "PLAY", "F12 Amp", "PRE", "POST")
	}
	p := dirtyAmp(t)
	p.width, p.height = 120, 32
	p.recorder = &testRecorder{}
	applyPackMessage(&p, tea.KeyPressMsg{Code: '/', Mod: tea.ModShift})
	for q, want := range map[string]string{"j tone": "j Tone Down", "delay": "F5 FX", "recording": "v Record", "ctrl+k": "Commands"} {
		p.helpSearch = &helpFilter{query: q}
		panelView(t, p, want)
	}
	p.helpSearch = nil
	p.height = 100
	sendLibrary(&p, tea.KeyRight)
	if p.helpTop == 0 {
		t.Fatal("category jump ignored")
	}
}

func TestCommandPalette(t *testing.T) {
	p := dirtyAmp(t)
	showKeys(&p, 'u')
	commandKey(&p, 'k')
	panelView(t, p, "m Mute to type")
	showKeys(&p, 'q', 'u', 'v', tea.KeyEnter)
	if p.quitting || p.muted || p.palette == nil || p.palette.query != "" {
		t.Fatal("live typing reached controls")
	}
	sendLibrary(&p, 'm')
	showKeys(&p, []rune("delay feed")...)
	panelView(t, p, "Digital Delay Feedback")
	sendLibrary(&p, tea.KeyEnter)
	if !p.muted || p.palette != nil || p.page != delayPage || p.field != 3 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	commandKey(&p, 'k')
	showKeys(&p, 'p', 'l', 'a', 'y', tea.KeyEnter)
	if !p.playingView() {
		t.Fatal(p.View().Content)
	}
	commandKey(&p, 'k')
	applyPackMessage(&p, tea.BlurMsg{})
	if p.palette != nil || p.inputNotice == "" {
		t.Fatal("lost focus without ending text entry")
	}
}

func TestSearchAndSaveAliases(t *testing.T) {
	p := dirtyAmp(t)
	sendLibrary(&p, 'u')
	cmd := commandKey(&p, 'f')
	if p.pendingInput == nil || p.chooser == nil {
		t.Fatal(p.View().Content)
	}
	if cmd != nil {
		applyPackMessage(&p, cmd())
	}
	showKeys(&p, 'm', 'q', 'u')
	if !p.muted || p.quitting || p.chooser.editing != "Search" {
		t.Fatal(p.View().Content)
	}
	showKeys(&p, tea.KeyEsc, tea.KeyEsc)
	commandKey(&p, 's')
	if p.chooser == nil || !p.chooser.saveRig {
		t.Fatal(p.View().Content)
	}
}

func TestWideAmpOverview(t *testing.T) {
	p := dirtyAmp(t)
	p.width, p.height = 120, 32
	p.recorder = &testRecorder{}
	sendLibrary(&p, '6')
	row := func() int {
		view := ansi.Strip(panelView(t, p, "CHANGES", "SESSION", "●", "Input A", "Gate → Comp"))
		return strings.Count(strings.Split(view, "SESSION")[0], "\n")
	}
	first := row()
	for _, take := range []recording.Status{{Active: true}, {Saving: true}, {}} {
		p.take = take
		if got := row(); got != first {
			t.Fatalf("SESSION moved %d to %d", first, got)
		}
	}
	p.held.Input = 1
	panelView(t, p, "CLIP", "lower interface")
	sendLibrary(&p, 'r')
	panelView(t, p, "Peaks cleared")
	p.peaksClearedUntil = p.peaksClearedUntil.Add(-2 * time.Second)
	for held, want := range map[float32]string{.01: "Low", .1: "OK", .9: "Hot"} {
		p.held.Input = held
		panelView(t, p, "PRE before input gain · "+want)
	}
}

func TestPerformanceMIDIAndScenes(t *testing.T) {
	p, s := showPanel(t)
	p.width, p.height = 120, 32
	showKeys(&p, tea.KeyF6, 's', 'A', tea.KeyEnter, tea.KeyTab, 'a', '1', tea.KeyEnter, 'a', '2', tea.KeyEnter, tea.KeyEsc, tea.KeyF12)
	panelView(t, p, "› A", "F7 A", "B   —", "C   —", "· Rig Lead", "CC85 Drums")
	s.Show.Bindings = []library.Binding{{CC: 42, Action: "Delay"}}
	panelView(t, p, "CC42 Delay")
	applyPackMessage(&p, midiLost{})
	panelView(t, p, "MIDI unavailable")
}

func TestDisplayOptionsAndDryStart(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	t.Setenv("FRETTY_DENSITY", "roomy")
	p := ampPanel("")
	p.display = displayDefaults()
	p.width, p.height = 150, 36
	view := panelView(t, p, "GET STARTED", "model_dir", "Ctrl+F")
	if strings.Contains(p.View().Content, "\x1b") || p.contentWidth() != 135 || strings.Contains(view, "Choose Cab") {
		t.Fatal(view)
	}
	commandKey(&p, 'k')
	showKeys(&p, []rune("theme")...)
	sendLibrary(&p, tea.KeyEnter)
	if p.display.themeName() != "default" {
		t.Fatal(p.display)
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("FRETTY_THEME", "contrast")
	t.Setenv("FRETTY_DENSITY", "auto")
	p.display = displayDefaults()
	commandKey(&p, 'k')
	showKeys(&p, []rune("density")...)
	sendLibrary(&p, tea.KeyEnter)
	if p.contentWidth() != 75 || !strings.Contains(p.View().Content, "\x1b[1;97;40m") {
		t.Fatal(p.display)
	}
}
