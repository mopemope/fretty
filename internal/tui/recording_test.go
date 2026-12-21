package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/recording"
	"github.com/mopemope/fretty.go/internal/tuner"
)

type testRecorder struct{ event recording.Status }

func (r *testRecorder) Status() recording.Status { return r.event }

func (r *testRecorder) Start(...string) {
	r.event = recording.Status{Generation: r.event.Generation + 1, Preparing: true}
}

func (r *testRecorder) Stop() {
	if r.event.Busy() {
		r.event = recording.Status{Generation: r.event.Generation, Saving: true}
	}
}

func TestRecordingKeys(t *testing.T) {
	key := func(c rune) tea.Msg { return tea.KeyPressMsg{Code: c} }
	size := tea.WindowSizeMsg{Width: 38, Height: 10}
	repeat := tea.KeyPressMsg{Code: 'v', IsRepeat: true}
	for name, msg := range map[string]tea.Msg{
		"toggle": key('v'), "mute": key('m'), "quit": key('q'),
		"interrupt": tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl},
		"blur":      tea.BlurMsg{},
		"width":     tea.WindowSizeMsg{Width: 37, Height: 10},
		"height":    tea.WindowSizeMsg{Width: 38, Height: 9},
		"tuner":     key('t'), "editor": key('e'),
	} {
		t.Run(name, func(t *testing.T) {
			var m dsp.Mono
			p := newPanel(&m.Controls, "test", config.Preset{})
			p.latest = func() tuner.Reading { return tuner.Reading{} }
			rec := &testRecorder{}
			p.recorder = rec
			if name == "editor" {
				p.rig = &dsp.Rig{}
			}
			send := func(msg tea.Msg) { next, _ := p.Update(msg); p = next.(panel) }
			send(size)
			send(key('v'))
			send(key('u'))
			send(repeat)
			if rec.event.Generation != 0 {
				t.Fatal(rec.event)
			}
			send(key('k'))
			send(key('v'))
			if !p.take.Preparing || !p.clicking || p.muted {
				t.Fatal(p.take)
			}
			rec.event = recording.Status{Generation: 1, Active: true, Frames: 65*48000 + 3}
			send(meterTick{})
			send(repeat)
			send(key('r'))
			view := p.View().Content
			if !strings.Contains(view, "REC 01:05  v Stop") || strings.Count(view, "\n") != 9 {
				t.Fatal(view)
			}
			for _, line := range strings.Split(view, "\n") {
				if ansi.StringWidth(line) > 38 {
					t.Fatal(line)
				}
			}
			send(msg)
			if !rec.event.Saving {
				t.Fatal(rec.event)
			}
			rec.event = recording.Status{Generation: 1, Path: "/home/test/fretty/recordings/take.wav"}
			send(meterTick{})
			send(size)
			send(tea.FocusMsg{})
			send(key('u'))
			if name == "tuner" || name == "editor" {
				send(key('v'))
			}
			if rec.event.Generation != 1 || rec.event.Busy() {
				t.Fatal(rec.event)
			}
		})
	}
}

func TestRecordingDisplay(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "test", config.Preset{})
	p.width, p.height = 38, 10
	p.held.Input = 1
	r := &testRecorder{}
	p.recorder = r
	for text, event := range map[string]recording.Status{
		"Preparing": {Generation: 2, Preparing: true},
		"Saving":    {Generation: 2, Saving: true},
		"WAV error": {Generation: 2, Err: errors.New("full")},
		"10m max":   {Generation: 2, Frames: recording.MaxFrames, Path: "/very/long/path/to/the/directory/fretty/recordings/20261217T000000Z-123456789abc.wav"},
	} {
		r.event = event
		p.refreshRecording()
		r.event = recording.Status{Generation: 1, Active: true}
		p.refreshRecording()
		view := p.View().Content
		if !strings.Contains(view, text) || !strings.Contains(view, p.clipHint()) || strings.Count(view, "\n") != 9 {
			t.Fatal(view)
		}
		if event.Path != "" && (!strings.Contains(view, "123456789abc.wav") || strings.Contains(view, "/recordings")) {
			t.Fatal(view)
		}
		for _, line := range strings.Split(view, "\n") {
			if ansi.StringWidth(line) > 38 {
				t.Fatal(line)
			}
		}
	}
}

// The focus-lost prefix contains a multibyte separator. The truncated file
// name must still use the full width.
func TestRecordingSavedWidthAfterFocusLoss(t *testing.T) {
	var m dsp.Mono
	p := newPanel(&m.Controls, "test", config.Preset{})
	p.recorder = &testRecorder{}
	p.recLostFocus = true
	p.take = recording.Status{Generation: 2, Path: "/rec/20261217T000000Z-123456789abc-long-take-name.wav"}
	lines := p.recordingLines(38)
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "Focus lost · Saved ") || ansi.StringWidth(lines[0]) != 38 {
		t.Fatalf("%q width %d", lines, ansi.StringWidth(strings.Join(lines, "")))
	}
}

func TestRecordingSaveVisibleInRhythm(t *testing.T) {
	p := ampPanel("")
	p.width, p.height = 38, 10
	rec := &testRecorder{}
	p.recorder = rec
	p.held.Input = 1
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'v')
	rec.event = recording.Status{Generation: 1, Active: true}
	applyPackMessage(&p, meterTick{})
	sendLibrary(&p, tea.KeyF10)
	sendLibrary(&p, 'v')
	panelView(t, p, "RHYTHM", "Saving recording")
	rec.event = recording.Status{Generation: 1, Path: "/home/test/fretty/recordings/take.wav"}
	applyPackMessage(&p, meterTick{})
	view := panelView(t, p, "RHYTHM", "Saved take.wav", "Esc Back", "q Quit")
	if strings.Count(view, "\n") != 9 {
		t.Fatal(view)
	}
}
