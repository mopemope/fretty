package tui

import (
	"context"
	"slices"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/tuner"
)

func TestMIDIStream(t *testing.T) {
	if !ValidMIDIPath("/dev/snd/midiC12D0") || ValidMIDIPath("/dev/snd/midiC0D0/../pcm") || ValidMIDIPath("") {
		t.Fatal("path")
	}
	for _, idle := range []bool{false, true} {
		var pipe [2]int
		if err := syscall.Pipe2(pipe[:], syscall.O_NONBLOCK); err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(t.Context())
		done := make(chan struct{})
		var events []midiEvent
		go func() {
			defer close(done)
			defer syscall.Close(pipe[0])
			readMIDI(ctx, pipe[0], func(m tea.Msg) { events = append(events, m.(midiEvent)) })
		}()
		if idle {
			cancel()
		} else {
			// Running status, interleaved clock, other channels and SysEx.
			if _, err := syscall.Write(pipe[1], []byte{0xb0, 20, 0xf8, 127, 21, 0, 0xb1, 7, 30, 0xc0, 2, 3, 0xf0, 1, 2, 0xf7, 0xb0, 11, 0x90, 1, 2}); err != nil {
				t.Fatal(err)
			}
		}
		syscall.Close(pipe[1])
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatal("reader did not exit")
		}
		cancel()
		if !idle && !slices.Equal(events, []midiEvent{{false, 20, 127}, {false, 21, 0}, {true, 2, 0}, {true, 3, 0}}) {
			t.Fatal(events)
		}
	}
}
func TestMIDIControls(t *testing.T) {
	p, _ := testLibrary(t)
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	cc := func(n, v byte) {
		m, _ := p.Update(midiEvent{number: n, value: v})
		p = m.(panel)
		if !p.muted || !p.controls.Muted() {
			t.Fatal("unmuted")
		}
	}
	cc(7, 0)
	cc(11, 127)
	cc(20, 0)
	if p.output != dsp.MinGainDB || p.input != dsp.MaxGainDB || !p.controls.Settings().Blocks[0].Bypass {
		t.Fatal("gain/bypass")
	}
	cc(20, 64)
	cc(64, 127)
	cc(64, 127)
	if !p.tuning() || p.controls.Settings().Blocks[0].Bypass {
		t.Fatal("tuner or block")
	}
	cc(64, 0)
	if p.tuning() {
		t.Fatal("still tuning")
	}
	p.blurred = true
	cc(7, 127)
	if p.output != dsp.MinGainDB {
		t.Fatal("blur")
	}
}
func TestMIDIPreset(t *testing.T) {
	p, s := testLibrary(t)
	q := p.currentPreset()
	for _, name := range []string{"a", "b", "c"} {
		q.Name = name
		if err := library.SaveAs(s.Dir, name+".json", q); err != nil {
			t.Fatal(err)
		}
		if err := s.IncludeSaved(name + ".json"); err != nil {
			t.Fatal(err)
		}
	}
	for _, step := range []struct {
		event midiEvent
		want  string
	}{
		{midiEvent{program: true, number: 1}, "b"},
		{midiEvent{number: 80, value: 127}, "c"},
		{midiEvent{number: 80, value: 127}, "a"},
		{midiEvent{number: 81, value: 127}, "c"},
	} {
		s.Next = nil
		m, cmd := p.Update(step.event)
		if cmd == nil {
			t.Fatal("missing switch")
		}
		if _, again := m.Update(step.event); again != nil {
			t.Fatal("busy")
		}
		m, _ = m.Update(tea.KeyPressMsg{Code: 'p', Text: "p"})
		if m.(panel).browser.queued != "" {
			t.Fatal("stale draft queued")
		}
		m, _ = m.Update(cmd())
		if !m.(panel).muted || s.Next == nil || s.Next.Preset.Name != step.want || !s.Next.Mono.Muted() {
			t.Fatalf("want %s", step.want)
		}
		p = sessionPanel(s.Next, s)
	}
}

func TestMIDIDuplicateRig(t *testing.T) {
	p, s := testLibrary(t)
	q := p.currentPreset()
	for _, file := range []string{"a.json", "b.json", "c.json"} {
		if file == "c.json" {
			q.Name = "third"
		}
		if err := library.SaveAs(s.Dir, file, q); err != nil {
			t.Fatal(err)
		}
		if err := s.IncludeSaved(file); err != nil {
			t.Fatal(err)
		}
	}
	// A and B contain identical JSON. PC 1 selects B, so next must select C.
	for _, event := range []midiEvent{{program: true, number: 1}, {number: 80, value: 127}} {
		s.Next = nil
		m, cmd := p.Update(event)
		if cmd == nil {
			t.Fatal("missing switch")
		}
		m.Update(cmd())
		if s.Next == nil {
			t.Fatal("no preset")
		}
		p = sessionPanel(s.Next, s)
	}
	if s.Next.Preset.Name != "third" {
		t.Fatal("stuck on duplicate Rig")
	}
}
