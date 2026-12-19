package tui

import (
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/recording"
)

func TestLiveGainReset(t *testing.T) {
	p := ampPanel("")
	key := func(k rune) { sendLibrary(&p, k) }
	key(tea.KeyDown)
	for range 18 {
		key(tea.KeyLeft)
	}
	key('u')
	key('0')
	panelView(t, p, "Press 0 again", "OUTPUT", "0 dB")
	next, _ := p.Update(tea.KeyPressMsg{Code: '0', IsRepeat: true})
	p = next.(panel)
	if p.output != -18 {
		t.Fatal("repeat confirmed reset")
	}
	p.resetUntil = time.Now().Add(-time.Second)
	key('0')
	key(tea.KeyUp)
	key(tea.KeyDown)
	key('0')
	if _, out := p.controls.GainTargets(); out != -18 {
		t.Fatal(out)
	}
	key('m')
	if !p.controls.Muted() || !p.resetUntil.IsZero() {
		t.Fatal("mute did not cancel")
	}
	key('u')
	key('0')
	if p.output != -18 {
		t.Fatal(p.output)
	}
	key('0')
	if _, out := p.controls.GainTargets(); out != 0 {
		t.Fatal(out)
	}
}

func TestPlayView(t *testing.T) {
	p := ampPanel("")
	p.recorder = &testRecorder{}
	key := func(k rune) { sendLibrary(&p, k) }
	key('u')
	key('d')
	key(tea.KeyF12)
	panelView(t, p, "PLAY", "v Record", "Rock 8", "Esc Back")
	key('v')
	p.held.Input = 1
	for _, width := range []int{38, 50, 60, 80, 120} {
		p.width = width
		for p.height = 10; p.height <= 30; p.height++ {
			panelView(t, p, "PLAY", "v Stop", "Rock 8", "PRE", "POST", "m Mute", "q Quit")
		}
	}
	key(tea.KeyEsc)
	key(tea.KeyEsc)
	if p.quitting || p.playView || p.muted || !p.clicking || !p.take.Preparing {
		t.Fatal(p.View().Content)
	}
	key('m')
	key('u')
	panelView(t, p, "d Drums resume")
	if p.clicking {
		t.Fatal("auto resume")
	}
}

func TestStopFromOverlay(t *testing.T) {
	for _, overlay := range []rune{tea.KeyF1, '?', 'o'} {
		p := ampPanel(t.TempDir())
		p.recorder = &testRecorder{}
		for _, k := range []rune{'u', 'd', 'v', overlay} {
			sendLibrary(&p, k)
		}
		if overlay == 'o' {
			p.chooser.scanning = false
			sendLibrary(&p, tea.KeyEnter)
			panelView(t, p, recordingBlocked)
		}
		panelView(t, p, "v Stop")
		sendLibrary(&p, 'v')
		if p.chooser != nil && p.chooser.status == recordingBlocked {
			t.Fatal("stale recording request")
		}
		if !p.take.Saving || !p.clicking || p.muted {
			t.Fatal(p.View().Content)
		}
	}
}

func TestFocusRecordingNotice(t *testing.T) {
	p := ampPanel("")
	r := &testRecorder{}
	p.recorder = r
	for _, k := range "udv" {
		sendLibrary(&p, k)
	}
	send := func(msg tea.Msg) { m, _ := p.Update(msg); p = m.(panel) }
	send(tea.BlurMsg{})
	send(tea.FocusMsg{})
	panelView(t, p, "Focus lost", "Saving", "Rock 8")
	r.event = recording.Status{Generation: 1, Path: "take.wav"}
	send(meterTick{})
	panelView(t, p, "Focus lost", "Saved", "take.wav", "Live")
	sendLibrary(&p, 'v')
	if p.recLostFocus || !p.take.Preparing {
		t.Fatal(p.take)
	}
}
