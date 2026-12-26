package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/library"
)

func TestTunerSettings(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if len(tunings) != library.TuningCount {
		t.Fatal("song and tuner sets differ")
	}
	s := newTuningScreen()
	showKeys(&s.panel, 'u', 't', 't')
	if s.muted {
		t.Fatal("default dry monitor muted")
	}
	showKeys(&s.panel, 'z')
	panelView(t, s.panel, "Mute on entry ON")
	if !s.controls.Muted() {
		t.Fatal("silent mode did not mute")
	}
	showKeys(&s.panel, tea.KeyF8, tea.KeyF6, tea.KeyF6, tea.KeyF6, tea.KeyF6, tea.KeyF6, '6', 'l', 's')
	panelView(t, s.panel, "Tuner settings saved")
	next := newTuningScreen()
	showKeys(&next.panel, 't', 'u')
	next.loadTunerSettings()
	next.width, next.height = 100, 26
	if next.muted || next.controls.Muted() {
		t.Fatal("loading changed live mute")
	}
	showKeys(&next.panel, 't')
	if !next.muted || !next.controls.Muted() || next.largeTuner() {
		t.Fatal("missing mute or layout")
	}
	panelView(t, next.panel, "A4=441", "Drop C Fixed", "S6  C2", "Silent ON")
	showKeys(&next.panel, 'l')
	if !next.largeTuner() {
		t.Fatal("layout not restored")
	}
	showKeys(&next.panel, 't')
	if !next.muted || !next.controls.Muted() {
		t.Fatal("leaving unmuted")
	}
	showKeys(&next.panel, 't', 'z')
	if !next.muted || !next.controls.Muted() {
		t.Fatal("disabling unmuted")
	}
}

func TestTunerInvalidSettings(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, bad := range []library.TunerPreferences{{Silent: true}, {A4: 429}, {A4: 442, Set: len(tunings)}, {A4: 441, Target: 8}} {
		if err := library.TunerSettings.Save(bad); err != nil {
			t.Fatal(err)
		}
		s := newTuningScreen()
		s.loadTunerSettings()
		if s.tunerA4 != 440 || s.set != 0 || s.target != chromatic {
			t.Fatal("partial restore")
		}
		showKeys(&s.panel, 's')
		panelView(t, s.panel, "Cannot save tuner settings")
		var got library.TunerPreferences
		if library.TunerSettings.Load(&got) != nil || got != bad {
			t.Fatal("overwrote invalid file")
		}
	}
}

func TestTunerLowStrings(t *testing.T) {
	if tunerGlyphs['1'][0] == "" {
		t.Fatal("missing low octave")
	}
	for i, set := range tunings {
		s := newTuningScreen()
		s.set = i
		showKeys(&s.panel, 'd')
		for range 3 {
			s.read(-200)
		}
		if (s.confirmed == 1<<5) != (set.strings[5] == 38) {
			t.Fatalf("%s marks %b", set.name, s.confirmed)
		}
	}
}
