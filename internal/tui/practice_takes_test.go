package tui

import (
	tea "charm.land/bubbletea/v2"
	"context"
	"testing"
)

type takeSaver struct {
	testRecorder
	saved  int
	sample float32
}

func (r *takeSaver) SavePractice(_ context.Context, a [2][]float32, _ ...string) (string, error) {
	r.saved++
	r.sample = a[0][0]
	return "/test/selected.wav", nil
}

func TestPracticeTakeControls(t *testing.T) {
	p, _ := practiceScreen(t)
	recorder := new(takeSaver)
	p.recorder = recorder
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	m := p.practice
	m.settings.Loop = true
	m.baseline.Settings = m.settings
	m.frame = 48000
	panelView(t, p, "v Takes")
	cmd := sendLibrary(&p, 'v')
	sendLibrary(&p, 'm')
	applyPackMessage(&p, cmd())
	if m.takes != nil || !p.muted {
		t.Fatal("late result armed capture")
	}
	arm := func() {
		cmd := sendLibrary(&p, 'v')
		if cmd == nil {
			t.Fatal(p.View().Content)
		}
		applyPackMessage(&p, cmd())
		panelView(t, p, "u Start recording")
		if !p.muted || m.player.Status().Playing {
			t.Fatal("recorded before consent")
		}
		sendLibrary(&p, 'u')
		if p.muted || m.player.Status().Frame != 0 {
			t.Fatal("start at A", p.View().Content)
		}
	}
	lap := func(sample float32) {
		block := m.player.Block()
		l, r := make([]float32, m.track.Len()), make([]float32, m.track.Len())
		l[0] = sample
		block.Capture(l, r)
		block.Mix(l, r)
		if !block.Commit() {
			t.Fatal("not committed")
		}
	}
	arm()
	lap(.125)
	p.held.Output = 1
	panelView(t, p, "CLIP POST")
	sendLibrary(&p, 'X')
	if p.held.Output != 0 || p.muted {
		t.Fatal("clear peaks during capture")
	}
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	if !p.muted || m.player.Status().Playing || m.takes.audio.Count() != 1 {
		t.Fatal("focus")
	}
	panelView(t, p, "In memory")
	sendLibrary(&p, tea.KeyEsc)
	panelView(t, p, "Discard unsaved")
	sendLibrary(&p, 'y')
	arm()
	for i := range 3 {
		lap(float32(i+1) / 4)
	}
	applyPackMessage(&p, meterTick{})
	if !p.muted || !p.controls.Muted() || recorder.saved != 0 {
		t.Fatal("auto stop/save")
	}
	panelView(t, p, "Space Listen", "s Save")
	sendLibrary(&p, '2')
	sendLibrary(&p, ' ')
	if p.muted || !m.player.Block().Listening() {
		t.Fatal("no audition")
	}
	if sendLibrary(&p, 's') != nil {
		t.Fatal("saved during playback")
	}
	block := m.player.Block()
	block.Mix(make([]float32, m.track.Len()), make([]float32, m.track.Len()))
	applyPackMessage(&p, meterTick{})
	if p.muted || !block.Commit() {
		t.Fatal("audition ended before publication")
	}
	applyPackMessage(&p, meterTick{})
	if !p.muted || !p.controls.Muted() {
		t.Fatal("audition did not mute")
	}
	cmd = sendLibrary(&p, 's')
	if cmd == nil {
		t.Fatal(p.View().Content)
	}
	if sendLibrary(&p, 's') != nil {
		t.Fatal("concurrent save")
	}
	applyPackMessage(&p, cmd())
	panelView(t, p, "selected.wav")
	if recorder.sample != .5 || recorder.saved != 1 {
		t.Fatal("saved wrong lap")
	}
	sendLibrary(&p, ' ')
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 32, Height: 8})
	panelView(t, p, "Takes", "Resize")
	sendLibrary(&p, 'q')
	if m.takes == nil || m.takes.discard {
		t.Fatal("hidden discard prompt")
	}
	applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
	if !p.muted || !p.practicing() || m.player.Status().Playing {
		t.Fatal("resize")
	}
	panelView(t, p, "selected.wav")
	sendLibrary(&p, ' ')
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl})
	if !p.quitting || !p.controls.Muted() || m.player.Status().Playing {
		t.Fatal("Ctrl+C during audition")
	}

}

func TestPracticeTimingControls(t *testing.T) {
	p, _ := practiceScreen(t)
	p.width, p.height = 38, 10
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	m := p.practice
	m.settings.Loop, m.settings.BPM = true, 120
	before := m.settings
	cmd := sendLibrary(&p, 'v')
	applyPackMessage(&p, cmd())
	sendLibrary(&p, 'u')
	for i := range 3 {
		b := m.player.Block()
		l, r := make([]float32, m.track.Len()), make([]float32, m.track.Len())
		if i != 1 {
			l[48*510], l[48*1540] = .3, .2
		}
		b.CaptureInput(l)
		b.Capture(l, r)
		b.Mix(l, r)
		if !b.Commit() {
			t.Fatal("commit")
		}
	}
	applyPackMessage(&p, meterTick{})
	panelView(t, p, "t Timing")
	sendLibrary(&p, 't')
	panelView(t, p, "Grid 1/4", "#2  00:01.500  +40.0 ms", "SD ms")
	showKeys(&p, '2', 'r')
	panelView(t, p, "No picks")
	showKeys(&p, '3', 'g', '}', ']')
	panelView(t, p, "Grid 1/8", "RTT 11 ms", "+29.0 ms")
	sendLibrary(&p, tea.KeyLeft)
	panelView(t, p, "#1", "-1.0 ms")
	showKeys(&p, tea.KeyRight, 'r')
	panelView(t, p, "Discard unsaved")
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	sendLibrary(&p, 'y')
	if m.takes == nil || !p.muted {
		t.Fatal("discard on blur")
	}
	showKeys(&p, 'r', 'n', tea.KeyEsc)
	panelView(t, p, "Space Listen")
	showKeys(&p, 't', 'r', 'y')
	if m.takes != nil || !p.muted || m.settings.A != 48000 || m.frame != 48000 || m.settings.B != 96000 || !m.settings.Loop {
		t.Fatal(m.settings, m.frame, p.View().Content)
	}
	sendHistoryKey(&p, 'z')
	if m.settings != before || !p.muted {
		t.Fatal("retry undo", m.settings)
	}
}
