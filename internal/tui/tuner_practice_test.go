package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/tuner"
)

func TestTunerSavedNotice(t *testing.T) {
	s := newTuningScreen()
	rec := &testRecorder{event: recording.Status{Generation: 1, Path: "/録音/" + strings.Repeat("long", 18) + ".wav"}}
	s.recorder = rec
	s.read(0)
	for h := 10; h <= 14; h++ {
		s.height = h
		panelView(t, s.panel, "Saved", "F6", "1–6", "F7", "F9", "Muted", "82.41 Hz", "q Quit")
	}
	s.now = s.now.Add(3 * time.Second)
	if v := s.read(0); strings.Contains(v, "Saved") || strings.Contains(v, "long") {
		t.Fatal(v)
	}
	sendLibrary(&s.panel, '?')
	panelView(t, s.panel, "Saved", "/録音/", ".wav")
}

func TestTunerRecordingFailures(t *testing.T) {
	for _, tc := range []struct{ mix, di, notice string }{
		{"", "", "WAV error"}, {"/mix.wav", "", "DI failed"}, {"", "/dry.wav", "Mix failed"},
	} {
		s := newTuningScreen()
		s.recorder = &testRecorder{event: recording.Status{Generation: 2, Pair: true, Path: tc.mix, DIPath: tc.di, Err: errors.New("no space")}}
		s.controls.PublishPeaks(dsp.Peaks{Input: 1})
		s.read(0)
		s.now = s.now.Add(time.Minute)
		s.read(0)
		panelView(t, s.panel, tc.notice, "Muted", "F6", "1–6", "F7–F9", "CLIP", "r Clear", "82.41 Hz")
		sendLibrary(&s.panel, '?')
		panelView(t, s.panel, tc.mix, tc.di, "no space")
	}
}

func TestTunerPitchPoll(t *testing.T) {
	s := newTuningScreen()
	count := 0
	rec := &testRecorder{}
	s.recorder = rec
	latest := s.latest
	s.latest = func() tuner.Reading { count++; return latest() }
	next := func() tea.Msg {
		t.Helper()
		cmds, ok := applyPackMessage(&s.panel, meterTick{})().(tea.BatchMsg)
		if !ok || len(cmds) != 2 {
			t.Fatal("expected meter and pitch ticks")
		}
		return cmds[1]()
	}
	tick := next()
	s.now = s.now.Add(pitchInterval)
	s.sample.At, s.sample.Generation, s.sample.Hz = s.now, s.generation, 110
	s.controls.PublishPeaks(dsp.Peaks{Input: 1})
	rec.event = recording.Status{Generation: 1, Saving: true}
	if applyPackMessage(&s.panel, tick) == nil || count != 2 || s.held.Input != 0 || s.take.Saving {
		t.Fatal("extra meter work or missing second poll", count)
	}
	panelView(t, s.panel, "110.00 Hz", "In range")
	applyPackMessage(&s.panel, tick)
	if count != 2 {
		t.Fatal("duplicate tick")
	}
	stale := next()
	if s.held.Input != 1 || !s.take.Saving {
		t.Fatal("missed regular meter or recording update")
	}
	sendLibrary(&s.panel, 't')
	applyPackMessage(&s.panel, stale)
	sendLibrary(&s.panel, 't')
	applyPackMessage(&s.panel, stale)
	if count != 3 {
		t.Fatal("poll survived closing the tuner", count)
	}
}

func TestTunerLargeReadout(t *testing.T) {
	s := newTuningScreen()
	sendLibrary(&s.panel, '6')
	for _, size := range [][2]int{{80, 22}, {100, 28}, {120, 40}} {
		s.width, s.height = size[0], size[1]
		for theme := range themes {
			s.display.theme = theme
			s.resetTunerHistory()
			s.controls.PublishPeaks(dsp.Peaks{Input: 1})
			v := s.read(-10)
			if s.contentWidth() <= 68 || !strings.Contains(v, "ADJUST") || !strings.Contains(v, "Tune up") || !strings.Contains(v, "S6  E2") || !strings.Contains(v, "Input E2") {
				t.Fatal(v)
			}
			for _, line := range strings.Split(v, "\n") {
				if ansi.StringWidth(line) >= s.width || strings.Contains(line, "…") {
					t.Fatal(v)
				}
			}
			for range 3 {
				s.read(0)
			}
			panelView(t, s.panel, "◆", "OK", "CLIP", "r Clear", "Muted")
		}
	}
	s.width, s.height = 79, 21
	if v := s.read(0); strings.Contains(v, "ADJUST") {
		t.Fatal(v)
	}
}

func TestTunerRecordingPairAndPreview(t *testing.T) {
	s := newTuningScreen()
	rec := &testRecorder{event: recording.Status{Generation: 7, Pair: true, Saving: true}}
	s.recorder = rec
	s.read(0)
	s.now = s.now.Add(time.Minute)
	s.read(0)
	panelView(t, s.panel, "Saving WAV", "Muted", "F7")
	rec.event = recording.Status{Generation: 7, Pair: true, Path: "/rec/mix.wav", DIPath: "/rec/dry.wav"}
	s.read(0)
	sendLibrary(&s.panel, '?')
	panelView(t, s.panel, "Mix saved /rec/mix.wav", "DI saved /rec/dry.wav")
	sendLibrary(&s.panel, tea.KeyEsc)
	p, session := testLibrary(t)
	session.Return = &library.Ready{}
	p.width, p.height = 38, 10
	p.latest = s.latest
	p.recorder = rec
	p.held.Input = 1
	sendLibrary(&p, 't')
	panelView(t, p, "F6", "1–6", "y Keep / n Revert", "CLIP", "q Quit")
}

func TestTunerLargeAccidentals(t *testing.T) {
	s := newTuningScreen()
	s.width, s.height = 80, 22
	for range 3 {
		sendLibrary(&s.panel, tea.KeyF6)
	}
	sendLibrary(&s.panel, '6')
	for _, tc := range []struct {
		cents      float64
		want, icon string
	}{
		{-110, "Tune up", "↑"}, {-90, "Tune down", "↓"}, {-100, "In range", "·"}, {-300, "Check string", "?"},
	} {
		s.resetTunerHistory()
		v := s.read(tc.cents)
		if !strings.Contains(v, "ADJUST") || !strings.Contains(v, tc.want) || strings.Contains(v, "…") || !strings.Contains(v, "S6  D#2") {
			t.Fatal(v)
		}
		rows := strings.Split(v, "\n")
		for i, l := range rows {
			if !strings.Contains(l, "ADJUST") {
				continue
			}
			for j, glyph := range tunerColumn("ADJUST", tc.icon, "", 23)[1:] {
				if i+1+j >= len(rows) || !strings.HasSuffix(rows[i+1+j], " │ "+ansi.Strip(glyph)+strings.Repeat(" ", 23-ansi.StringWidth(glyph))+" │") {
					t.Fatal(v)
				}
			}
		}
	}
	s.display.density = 1
	if v := s.read(0); strings.Contains(v, "ADJUST") || s.contentWidth() > 68 {
		t.Fatal(v)
	}
}

func TestTunerPollAfterResize(t *testing.T) {
	s := newTuningScreen()
	s.read(0)
	old := s.pendingPitch
	applyPackMessage(&s.panel, tea.WindowSizeMsg{Width: 37, Height: 10})
	applyPackMessage(&s.panel, meterTick{})
	if s.pendingPitch != nil || !s.muted {
		t.Fatal("scheduled while too small")
	}
	applyPackMessage(&s.panel, tea.WindowSizeMsg{Width: 80, Height: 22})
	s.read(0)
	current := s.pendingPitch
	if current == nil || current == old {
		t.Fatal("missing fresh tick")
	}
	s.now = s.now.Add(pitchInterval)
	s.sample.At, s.sample.Hz = s.now, 110
	applyPackMessage(&s.panel, old)
	panelView(t, s.panel, "82.41 Hz", "Muted")
	applyPackMessage(&s.panel, current)
	panelView(t, s.panel, "110.00 Hz", "Muted")
	sendLibrary(&s.panel, '?')
	applyPackMessage(&s.panel, meterTick{})
	if s.pendingPitch != nil {
		t.Fatal("scheduled while reading help")
	}
}

func TestTunerSecondPollBeforeMeters(t *testing.T) {
	s := newTuningScreen()
	s.read(0)
	if pitchInterval > 40*time.Millisecond || 2*pitchInterval >= meterInterval {
		t.Fatal("pitch polling too slow")
	}
	first := s.pendingPitch
	s.now = s.now.Add(pitchInterval)
	next := applyPackMessage(&s.panel, first)
	if next == nil || s.pendingPitch == nil || s.pendingPitch == first {
		t.Fatal("no second pitch poll")
	}
	s.controls.PublishPeaks(dsp.Peaks{Input: 1})
	s.now = s.now.Add(pitchInterval)
	s.sample.At, s.sample.Hz = s.now, 110
	if cmd := applyPackMessage(&s.panel, next()); cmd != nil || s.pendingPitch != nil || s.held.Input != 0 {
		t.Fatal("pitch polling must stop before meters")
	}
	panelView(t, s.panel, "110.00 Hz")
}

func TestTunerSecondPollCancelled(t *testing.T) {
	s := newTuningScreen()
	s.read(0)
	applyPackMessage(&s.panel, s.pendingPitch)
	delayed := s.pendingPitch
	if delayed == nil || !delayed.last {
		t.Fatal("expected final pitch poll")
	}
	s.read(0)
	pending := s.pendingPitch
	s.now = s.now.Add(pitchInterval)
	s.sample.Hz, s.sample.At = 110, s.now
	if applyPackMessage(&s.panel, delayed) != nil || s.pendingPitch != pending {
		t.Fatal("old pitch poll displaced the current poll")
	}
	sendLibrary(&s.panel, '?')
	if applyPackMessage(&s.panel, pending) != nil || s.pendingPitch != nil || s.history[0].Hz == 110 {
		t.Fatal("hidden tuner kept polling")
	}
}
