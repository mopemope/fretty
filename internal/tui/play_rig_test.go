package tui

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/tuner"
)

func TestPlayRigKeys(t *testing.T) {
	p, s, entry := rigSlotPanel(t)
	if err := s.AssignRigSlot(1, entry); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 'u')
	if cmd := sendLibrary(&p, tea.KeyF3); cmd != nil || p.muted {
		t.Fatal("recall outside Play")
	}
	sendLibrary(&p, tea.KeyF12)
	panelView(t, p, "F2 Empty", "F3 Lead", "F4 Empty")
	sendLibrary(&p, tea.KeyF2)
	panelView(t, p, "Rig 1 Empty", "Live")
	if _, cmd := p.Update(tea.KeyPressMsg{Code: tea.KeyF3, IsRepeat: true}); cmd != nil || p.controls.Muted() {
		t.Fatal("repeated recall")
	}
	sendLibrary(&p, 'i')
	sendLibrary(&p, tea.KeyF2)
	if p.browser.paths == nil || p.browser.switching {
		t.Fatal("stole Library F2")
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, 'u')
	cmd := sendLibrary(&p, tea.KeyF3)
	if cmd == nil || !p.controls.Muted() {
		t.Fatal("missing muted fallback")
	}
	p.Update(cmd())
	if s.Next == nil || s.Next.Preset.RigPath != entry.Path || !s.Next.Mono.Muted() {
		t.Fatal("wrong Rig")
	}
	next := sessionPanel(s.Next, s)
	panelView(t, next, "PLAY", "Muted", "F3 Lead")
}

func TestPlayMIDILiveRig(t *testing.T) {
	p, s, entry := rigSlotPanel(t)
	s.MIDIDevice = "test"
	rec := &testRecorder{}
	p.recorder = rec
	if err := s.AssignRigSlot(2, entry); err != nil {
		t.Fatal(err)
	}
	s.Evaluate = func(_ context.Context, _ config.Preset, ready *library.Ready) (*library.Fade, error) {
		live, err := ready.Preset.Rig.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		return &library.Fade{Mono: live, Start: func() library.PollFade {
			live.SetMuted(false)
			return func() (bool, bool) { return true, true }
		}}, nil
	}
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyF12)
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	sendLibrary(&p, 'd')
	old := p.controls
	m, cmd := p.Update(midiEvent{number: 84, value: 127})
	panelView(t, m.(panel), "Rock 8", "BPM")
	if cmd == nil || old.Muted() {
		t.Fatal("expected live evaluation")
	}
	m, _ = m.Update(cmd())
	if m.(panel).controls != old || m.(panel).browser.poll == nil {
		t.Fatal("swapped before ack")
	}
	m, _ = m.Update(meterTick{})
	p = m.(panel)
	if !p.clicking || !p.drums || p.controls == old || p.muted || p.controls.Muted() || !p.playingView() || p.recorder != rec || p.browser.original.RigPath != entry.Path {
		t.Fatal(p.View().Content)
	}
	if _, cmd := p.Update(midiEvent{number: 84, value: 127}); cmd != nil {
		t.Fatal("held pedal repeated after fade")
	}
}

func TestPlayMIDIPedals(t *testing.T) {
	p, s, e := rigSlotPanel(t)
	if err := s.AssignRigSlot(0, e); err != nil {
		t.Fatal(err)
	}
	s.MIDIDevice = "test"
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	p.recorder = &testRecorder{}
	send := func(msg tea.Msg) {
		m, cmd := p.Update(msg)
		p = m.(panel)
		if cmd != nil {
			t.Fatal("unexpected switch", msg)
		}
	}
	cc := func(n, v byte) { send(midiEvent{number: n, value: v}) }
	tap := func(n byte) { cc(n, 127); cc(n, 0) }
	sendLibrary(&p, tea.KeyF12)
	tap(85)
	tap(87)
	if p.clicking || p.take.Busy() || !p.controls.Muted() {
		t.Fatal("muted")
	}
	sendLibrary(&p, 'u')
	cc(85, 64)
	cc(85, 127)
	cc(85, 0)
	if !p.clicking || !p.drums {
		t.Fatal("held drum switch")
	}
	tap(86)
	if !p.clicking || p.drums {
		t.Fatal("click")
	}
	cc(87, 127)
	cc(87, 127)
	cc(87, 0)
	tap(82)
	send(midiEvent{program: true})
	if !p.take.Preparing || !p.clicking || p.muted {
		t.Fatal("recording lost")
	}
	tap(87)
	if !p.take.Saving || !p.clicking {
		t.Fatal("stop recording")
	}
	tap(82)
	send(tea.BlurMsg{})
	cc(86, 127)
	send(tea.FocusMsg{})
	cc(86, 127)
	if !p.clicking {
		t.Fatal("held while blurred")
	}
	cc(86, 0)
	tap(86)
	if p.clicking {
		t.Fatal("stop click")
	}
	sendLibrary(&p, tea.KeyEsc)
	tap(85)
	if p.clicking {
		t.Fatal("outside Play")
	}
}

func TestPlayMIDITakeAndPreview(t *testing.T) {
	p, s := testLibrary(t)
	s.MIDIDevice = "test"
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	rec := &testRecorder{}
	p.recorder = rec
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyF12)
	sendLibrary(&p, 'v')
	if !p.take.Preparing {
		t.Fatal("v on Amp")
	}
	m, _ := p.Update(midiEvent{number: 64, value: 127})
	p = m.(panel)
	if !p.tuning() || !p.take.Saving {
		t.Fatal("tuner must stop recording")
	}
	sendLibrary(&p, 't')
	rec.event.Saving = false
	rec.event.Path = "take.wav"
	p.refreshRecording()
	s.Return = &library.Ready{}
	for _, cc := range []byte{82, 85, 86, 87} {
		m, cmd := p.Update(midiEvent{number: cc, value: 127})
		p = m.(panel)
		if cmd != nil || p.take.Busy() || p.clicking {
			t.Fatal("preview accepted pedal", cc)
		}
	}
	sendLibrary(&p, 't')
	panelView(t, p, "Preview", "q Quit")
}

func TestPlayRhythmDeclined(t *testing.T) {
	for _, key := range []rune{tea.KeyF2, tea.KeyF11, 'g'} {
		p, s, e := rigSlotPanel(t)
		if err := s.AssignRigSlot(0, e); err != nil {
			t.Fatal(err)
		}
		s.Evaluate = func(context.Context, config.Preset, *library.Ready) (*library.Fade, error) { return nil, nil }
		p.latest = func() tuner.Reading { return tuner.Reading{} }
		for _, k := range []rune{'u', 'd', tea.KeyF12} {
			sendLibrary(&p, k)
		}
		old := p.controls
		cmd := sendLibrary(&p, key)
		switch key {
		case tea.KeyF11:
			cmd = sendLibrary(&p, tea.KeyEnter)
		case 'g':
			cmd = sendLibrary(&p, 'p')
		}
		if cmd == nil || !p.clicking || p.controls.Muted() {
			t.Fatal("stopped during preparation", key)
		}
		m, _ := p.Update(cmd())
		p = m.(panel)
		if !p.clicking || p.muted || p.quitting || s.Next != nil || p.controls != old {
			t.Fatal("interrupted on declined fade", key)
		}
		panelView(t, p, "Rig unchanged")
		if key != 'g' {
			if p.browser.visible {
				t.Fatal("left Play after declined slot")
			}
			sendLibrary(&p, 'm')
			if !p.controls.Muted() || p.clicking {
				t.Fatal("mute ignored")
			}
		}
	}
}
