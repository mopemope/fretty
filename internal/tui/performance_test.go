package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/practice"
	"github.com/mopemope/fretty/internal/recording"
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
	sendLibrary(&p, '7')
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
		p.current.Input = held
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

func TestDryGuideBeforeUnmute(t *testing.T) {
	for _, size := range [][2]int{{38, 10}, {80, 24}, {112, 28}} {
		p := ampPanel("")
		p.width, p.height = size[0], size[1]
		panelView(t, p, "Check PRE while muted", "u Unmute", "PRE", "POST")
		p.held.Input = .1
		panelView(t, p, "Muted", "PRE detected", "u Unmute")
		p.held.Input = .9
		panelView(t, p, "Muted", "PRE hot", "check interface gain")
		p.held.Input = 1
		if v := panelView(t, p, "lower interface"); strings.Contains(v, "Check PRE while muted") {
			t.Fatal(v)
		}
		showKeys(&p, 'r', 'u')
		if v := panelView(t, p, "Live"); strings.Contains(v, "Check PRE while muted") {
			t.Fatal(v)
		}
	}
}

func TestDisplayOptionsAndDryStart(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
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

func TestUnavailableToneSearchIsolatesTyping(t *testing.T) {
	p := ampPanel("")
	p.amp.Disabled = "Switching unavailable"
	commandKey(&p, 'f')
	showKeys(&p, 'u', 'q', tea.KeyEnter)
	if !p.muted || p.quitting || p.chooser != nil || p.inputNotice == "" {
		t.Fatal("search text reached Amp", p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	if p.inputNotice != "" {
		t.Fatal("Esc did not dismiss search notice")
	}
}

func TestPaletteSaveDuringRecordingWrite(t *testing.T) {
	p := dirtyAmp(t)
	p.practice = &practicePanel{player: new(practice.Player)}
	p.take = recording.Status{Saving: true}
	commandKey(&p, 'k')
	showKeys(&p, []rune("save")...)
	items := p.commands()
	if len(items) != 1 || items[0].key != "s" {
		t.Fatalf("save matched unrelated commands: %+v", items)
	}
	sendLibrary(&p, tea.KeyEnter)
	if p.palette == nil || p.chooser != nil {
		t.Fatal("opened save before write finished")
	}
	p.take = recording.Status{}
	sendLibrary(&p, tea.KeyEnter)
	if p.chooser == nil || !p.chooser.saveRig {
		t.Fatal("lost selected command")
	}
}

func TestPaletteAmpClearsEditFocus(t *testing.T) {
	p := dirtyAmp(t)
	sendLibrary(&p, tea.KeyF12)
	commandKey(&p, 'k')
	showKeys(&p, 'a', 'm', 'p')
	if items := p.commands(); len(items) != 1 || items[0].label != "F12 Amp" {
		t.Fatal(items)
	}
	sendLibrary(&p, tea.KeyEnter)
	if p.playView {
		t.Fatal("F12 Amp did not leave Play")
	}
	for _, key := range []rune{'1', 'x', tea.KeyEnter} {
		p := dirtyAmp(t)
		showKeys(&p, tea.KeyF12, key)
		commandKey(&p, 'k')
		showKeys(&p, 'a', 'm', 'p', tea.KeyEnter)
		if p.knob != 0 || p.stageMix.active || p.playView || p.palette != nil {
			t.Fatal("Amp left edit focus active", key)
		}
	}
}
