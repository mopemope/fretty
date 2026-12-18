package tui

import (
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/recording"
	"github.com/mopemope/fretty.go/internal/tuner"
)

func panelView(t *testing.T, p panel, want ...string) string {
	t.Helper()
	view := p.View().Content
	lines := strings.Split(view, "\n")
	if len(lines) > p.height {
		t.Fatal(view)
	}
	for _, line := range lines {
		if ansi.StringWidth(line) > p.width {
			t.Fatal(view)
		}
	}
	for _, s := range want {
		if !strings.Contains(view, s) {
			t.Fatalf("missing %q\n%s", s, view)
		}
	}
	return view
}

func TestContextHelp(t *testing.T) {
	for _, screen := range []string{"Amp", "EQ 3/4", "Tuner", "Compare"} {
		p, _ := testLibrary(t)
		p.latest = func() tuner.Reading { return tuner.Reading{} }
		rec := &testRecorder{}
		switch screen {
		case "Amp":
			p.browser = nil
			p.recorder = rec
		case "EQ 3/4":
			p.page = 3
		case "Tuner":
			sendLibrary(&p, 't')
		case "Compare":
			p.comparison = &Comparison{}
		}
		before := p.controls.Settings()
		m, _ := p.Update(tea.KeyPressMsg{Code: '/', Mod: tea.ModShift, Text: "?"})
		p = m.(panel)
		panelView(t, p, "Help / "+screen, "m Mute")
		for _, c := range []rune{'u', 'v', 't', 'e', 'c', 's', 'i', 'g', tea.KeyRight, tea.KeyEnter} {
			if sendLibrary(&p, c) != nil {
				t.Fatal(c)
			}
		}
		for _, c := range []rune{'?', tea.KeyEsc} {
			m, _ = p.Update(tea.KeyPressMsg{Code: c, IsRepeat: true})
			p = m.(panel)
		}
		if !p.help || !p.controls.Muted() || p.screenName() != screen || rec.event.Generation != 0 || p.controls.Settings() != before || p.comparison != nil && (p.comparison.Second.Load() || p.comparison.Generation.Load() != 0) {
			t.Fatal(p.View().Content)
		}
		sendLibrary(&p, tea.KeyEsc)
		if p.help || p.quitting || p.screenName() != screen {
			t.Fatal(screen)
		}
		sendLibrary(&p, 'u')
		sendLibrary(&p, '?')
		sendLibrary(&p, 'v')
		if rec.event.Generation != 0 {
			t.Fatal(rec.event)
		}
		sendLibrary(&p, 'm')
		if !p.controls.Muted() || !p.help {
			t.Fatal(screen)
		}
		sendLibrary(&p, 'q')
		if !p.quitting {
			t.Fatal(screen)
		}
	}
}

func TestActionAvailability(t *testing.T) {
	p, _ := livePanel(t, true)
	sendLibrary(&p, tea.KeyEsc)
	panelView(t, p, "i Open Library (muted)", "g Open Live Library", "e Edit")
	sendLibrary(&p, 'm')
	if strings.Contains(panelView(t, p, "i Open Library"), "Live Library") {
		t.Fatal("muted live")
	}
	p = newDemo()
	p.width, p.height = 38, 10
	for _, s := range []string{"t Tuner", "e Edit", "v Record", "Open Library"} {
		if strings.Contains(panelView(t, p, "? Help"), s) {
			t.Fatal(s)
		}
	}
	p = newPanel(&dsp.Controls{}, "音🎸", config.Preset{})
	p.recorder = &testRecorder{}
	for _, size := range [][2]int{{38, 10}, {38, 11}, {53, 10}, {54, 10}, {73, 10}, {74, 11}, {80, 24}} {
		p.width, p.height = size[0], size[1]
		p.held.Input = 1
		p.take = recording.Status{}
		p.mute(true)
		if strings.Contains(panelView(t, p, "Unmute with u before recording", "CLIP"), "v Record") {
			t.Fatal("muted")
		}
		sendLibrary(&p, 'u')
		panelView(t, p, "v Record")
		for _, status := range []recording.Status{{Preparing: true}, {Active: true}, {Saving: true}, {Path: "/長い/保存先/録音.wav"}} {
			p.take = status
			for _, p.help = range []bool{false, true} {
				view := panelView(t, p, "CLIP", "m Mute")
				if status.Busy() && strings.Contains(view, "v Record") || status.Path != "" && (p.help != strings.Contains(view, "保存先") || !strings.Contains(view, "録音.wav")) {
					t.Fatal(view)
				}
			}
			p.help = false
		}
	}
	for _, size := range []tea.WindowSizeMsg{{Width: 37, Height: 10}, {Width: 38, Height: 9}} {
		m, _ := p.Update(size)
		p = m.(panel)
		sendLibrary(&p, '?')
		panelView(t, p, "Muted")
		if p.help || !p.controls.Muted() {
			t.Fatal(size)
		}
	}
}

func TestHelpLibraryPriority(t *testing.T) {
	p, s := testLibrary(t)
	sendLibrary(&p, 'i')
	sendLibrary(&p, '/')
	sendLibrary(&p, '?')
	if p.help || p.browser.text != "?" {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, 'd')
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, '?')
	if p.help || p.browser.exitAction == "" {
		t.Fatal("discard")
	}
	p, s = testLibrary(t)
	s.Return = &library.Ready{}
	p.held.Input = 1
	p.browser.notice = "Preview done"
	p.browser.status = "failure"
	sendLibrary(&p, '?')
	panelView(t, p, "y Keep / n Revert", "CLIP", "m Mute")
	if p.help || s.Return == nil {
		t.Fatal("preview")
	}
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	sendLibrary(&p, 't')
	sendLibrary(&p, '?')
	if p.help || strings.Contains(panelView(t, p, "TUNER", "y Keep / n Revert"), "? Help") {
		t.Fatal("preview help")
	}
}

func TestTunerRecordingResult(t *testing.T) {
	p := newPanel(&dsp.Controls{}, "test", config.Preset{})
	p.width, p.height = 38, 10
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	rec := &testRecorder{}
	p.recorder = rec
	for _, c := range "uvt" {
		sendLibrary(&p, c)
	}
	panelView(t, p, "Saving WAV", "Live")
	rec.event = recording.Status{Generation: 1, Path: "/保存/音.wav"}
	m, _ := p.Update(meterTick{})
	p = m.(panel)
	p.held.Input = 1
	for h := 10; h <= 24; h++ {
		p.height = h
		panelView(t, p, "/保存", "音.wav", "CLIP", "m Mute", "? Help")
	}
}

func TestHelpRecordingActions(t *testing.T) {
	p, _ := testLibrary(t)
	p.browser = nil
	rec := &testRecorder{}
	p.recorder = rec
	for _, key := range "uv" {
		sendLibrary(&p, key)
	}
	rec.event.Preparing, rec.event.Active = false, true
	p.refreshRecording()
	panelView(t, p, "REC", "v Stop")
	sendLibrary(&p, '?')
	if strings.Contains(panelView(t, p, "Help / Amp", "REC", "m Mute"), "v Stop") {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'v')
	if !rec.event.Active {
		t.Fatal("Help handled the recording shortcut")
	}
	sendLibrary(&p, tea.KeyEsc)
	panelView(t, p, "v Stop")
	sendLibrary(&p, 'v')
	if !rec.event.Saving {
		t.Fatal("recording could not be stopped after Help")
	}
}

func TestEditKeepsStageWithSavedRecordingAndClip(t *testing.T) {
	p, _ := testLibrary(t)
	p.browser = nil
	p.recorder = &testRecorder{event: recording.Status{Path: "/保存/音.wav"}}
	p.refreshRecording()
	p.held.Input = 1
	for _, page := range []int{1, 3} {
		p.goPage(page)
		for h := 10; h <= 11; h++ {
			p.height = h
			panelView(t, p, pageNames[page]+" Stage 1/1", "音.wav", "/保存", "CLIP", "m Mute")
		}
	}
}

func TestAmpPriority(t *testing.T) {
	p := ampPanel("")
	p.hasEffects, p.name = true, strings.Repeat("音", 100)
	p.recorder = &testRecorder{}
	p.held.Output = 1
	p.take.Err = io.ErrShortWrite
	panelView(t, p, "Muted", "音", "WAV error", "CLIP", "o Choose NAM", "u Unmute")
	sendLibrary(&p, 'b')
	panelView(t, p, "Dry", "BYPASS", "u Unmute")
	p.amp.Disabled = "--diagnostics --oversample 2"
	sendLibrary(&p, 'o')
	panelView(t, p, "--diagnostics", "--oversample 2", "fretty tui")
	sendLibrary(&p, tea.KeyEnter)
	if p.amp.Next != nil {
		t.Fatal("disabled load")
	}
	p, _ = testLibrary(t)
	panelView(t, p, "F11 Rigs", "original")
	p.browser = nil
	if strings.Contains(panelView(t, p), "F11 Rigs") {
		t.Fatal("no library")
	}
}
