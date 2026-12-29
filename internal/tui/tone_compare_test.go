package tui

import (
	"os"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

func TestToneCompareControls(t *testing.T) {
	p := dirtyAmp(t)
	sendLibrary(&p, 'b')
	sendLibrary(&p, 'z')
	panelView(t, p, "Resume effects")
	sendLibrary(&p, 'b')
	for _, k := range []rune{'1', tea.KeyEnter, '3', tea.KeyRight, 'x', tea.KeyRight, tea.KeyEsc, '7', 'u'} {
		sendLibrary(&p, k)
	}
	edited := p.ampState()
	sendLibrary(&p, 'z')
	panelView(t, p, "Tone A", "Muted", "B Edited", "PRE", "POST", "Esc", "u Unmute")
	if !p.controls.Muted() || p.controls.Settings() != p.baseline.edit {
		t.Fatal("A did not restore loaded settings")
	}
	sendLibrary(&p, 'u')
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'z', IsRepeat: true})
	for _, k := range []rune{'s', 'a', 'b', '1', tea.KeyRight, 'o', 'v'} {
		sendLibrary(&p, k)
	}
	sendHistoryKey(&p, 'z')
	if p.chooser != nil || p.muted || p.controls.Settings() != p.baseline.edit {
		t.Fatal("comparison allowed edits")
	}
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	if !p.controls.Muted() {
		t.Fatal("resumed on focus")
	}
	sendLibrary(&p, 'z')
	panelView(t, p, "Tone B", "Edited", "Muted")
	if p.ampState() != edited {
		t.Fatal("lost edits")
	}
	sendLibrary(&p, 'z')
	sendLibrary(&p, tea.KeyEsc)
	checkUnsaved(t, p, true)
	if p.ampState() != edited {
		t.Fatal("Esc lost edits")
	}
	sendHistoryKey(&p, 'z')
	if p.controls.Settings().Blocks[0].Bypass == edited.edit.Blocks[0].Bypass {
		t.Fatal("lost undo")
	}
}

// A bypassed synthetic stage leaves only the output gain. Unity and -20 dB
// on ±0.5 round exactly to ±0.5 and ±0.05 in float32, even across blocks.
func TestToneCompareSignal(t *testing.T) {
	for _, split := range []int{1, 3} {
		file, _ := testCapture(t, t.TempDir())
		r, err := library.Prepare(config.Preset{Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: file, Bypass: true, Mix: 1}}}})
		if err != nil {
			t.Fatal(err)
		}
		p := newPanel(&r.Mono.Controls, "Rig", r.Preset)
		p.attachAmp(&AmpPort{})
		p.width, p.height = 80, 24
		sendLibrary(&p, tea.KeyDown)
		for range 20 {
			sendLibrary(&p, tea.KeyLeft)
		}
		for _, want := range []float32{.5, .05, .5} {
			sendLibrary(&p, 'z')
			if !r.Mono.Muted() {
				t.Fatal("switched live")
			}
			sendLibrary(&p, 'u')
			buf := []float32{.5, 0, -.5}
			for i := 0; i < len(buf); i += split {
				b := buf[i : i+split]
				if !r.Mono.Process(b, b) {
					t.Fatal("process")
				}
			}
			if buf[0] != want || buf[1] != 0 || buf[2] != -want {
				t.Fatalf("split %d got %v want ±%g", split, buf, want)
			}
		}
	}
}

func TestToneCompareRigReturn(t *testing.T) {
	p, _ := testLibrary(t)
	p.browser = nil
	port := &AmpPort{}
	p.attachAmp(port)
	// A replacement with the same bytes in another location still goes
	// through the stopped switch. Keep the original pinned baseline.
	old := p.rig.Blocks[0].File
	replacement, _ := testCapture(t, t.TempDir())
	p.rig.Blocks[0].File = replacement
	port.resume = p.baseline
	p.attachAmp(port)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	showKeys(&p, tea.KeyF5, 'a', 'f', 's', 'f', tea.KeyEnter, 'f', tea.KeyDelete, 'y', tea.KeyEsc, tea.KeyEsc)
	sendLibrary(&p, tea.KeyRight)
	edited := p.ampState()

	cmd := sendLibrary(&p, 'z')
	if cmd == nil {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "Preparing A and B", "Muted")
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	deliverAmp(t, &p, cmd)
	if port.Next != nil || !p.muted || p.tone != nil {
		t.Fatal("late result changed the stream")
	}

	deliverAmp(t, &p, sendLibrary(&p, 'z'))
	reopen := func(file string) {
		t.Helper()
		n := port.Next
		if n == nil || !n.Mono.Muted() || n.Preset.Rig.Blocks[0].File != file {
			t.Fatal(p.View().Content)
		}
		port.Next = nil
		p = newPanel(&n.Mono.Controls, "RIG", n.Preset)
		p.attachAmp(port)
		p.width, p.height = 80, 24
	}
	reopen(old)
	panelView(t, p, "Tone A", "Muted")
	if err := os.WriteFile(replacement, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, tea.KeyEsc)
	reopen(replacement)
	checkUnsaved(t, p, true)
	if p.ampState() != edited || !p.chainChanged || len(p.presetUndo[0]) != 1 || p.fxBank == nil {
		t.Fatal("lost B")
	}
	sendHistoryKey(&p, 'z')
	if p.input != 0 {
		t.Fatal("lost history")
	}
	deliverAmp(t, &p, sendLibrary(&p, 'z'))
	panelView(t, p, "Load failed", "B edits kept", "Muted")
	if port.Next != nil {
		t.Fatal("accepted changed asset")
	}
}

func TestToneCompareDemo(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	sendLibrary(&p, 'z')
	panelView(t, p, "No edits to compare")
	for _, k := range []rune{'c', tea.KeyDown, tea.KeyEnter, tea.KeyLeft, '3', tea.KeyRight} {
		sendLibrary(&p, k)
	}
	panelView(t, p, "z Tone A/B")
	p.take = recording.Status{Saving: true}
	sendLibrary(&p, 'z')
	panelView(t, p, recordingBlocked)
	p.take = recording.Status{}
	sendLibrary(&p, 'z')
	a := panelView(t, p, "Tone A", "INPUT +0 dB", "2×12 Open.wav", "1×12 Alnico.wav", "Bass")
	if !strings.Contains(strings.Split(a, "CHANGES")[0], "2×12 Open.wav") {
		t.Fatal(a)
	}
	sendLibrary(&p, 'z')
	b := panelView(t, p, "Tone B", "INPUT -1 dB")
	if !strings.Contains(strings.Split(b, "CHANGES")[0], "1×12 Alnico.wav") {
		t.Fatal(b)
	}
	sendLibrary(&p, tea.KeyEsc)
	sendLibrary(&p, 's')
	panelView(t, p, "CHANGES · 3", "1×12 Alnico.wav")
}

func TestDIEditComparison(t *testing.T) {
	m := pickerFixture(t)
	pickerRun(t, &m, tea.KeyEnter)
	pickerRun(t, &m, tea.KeyEnter)
	rig, dry, err := m.session.EditSource()
	if err != nil {
		t.Fatal(err)
	}
	ready, err := library.Prepare(rig)
	if err != nil {
		t.Fatal(err)
	}
	di := &DILoop{Dry: dry}
	p := newPanel(&ready.Mono.Controls, "Rig", ready.Preset)
	p.attachAmp(&AmpPort{DI: di, Blocks: ready.Mono.SessionBlocks(""), RigDir: m.cfg.RigDir})
	p.width, p.height = 100, 24
	sendLibrary(&p, tea.KeyRight)
	sendLibrary(&p, 'u')
	panelView(t, p, "DI", "-18dB")
	if p.muted || !p.ampUnsaved() {
		t.Fatal("editing unavailable")
	}
	applyPackMessage(&p, tea.BlurMsg{})
	if !p.controls.Muted() {
		t.Fatal("focus loss did not mute DI")
	}
	applyPackMessage(&p, tea.FocusMsg{})
	edited := p.ampState()
	stale := sendLibrary(&p, 'z')
	if stale == nil || !p.muted || !p.tone.loading {
		t.Fatal("missing DI renderer")
	}
	sendLibrary(&p, tea.KeyEsc)
	worker := sendLibrary(&p, 'z')
	applyPackMessage(&p, stale())
	if di.Preview.Load() != nil || p.tone == nil || !p.tone.loading {
		t.Fatal("stale result")
	}
	applyPackMessage(&p, worker())
	a := di.Preview.Load()
	if a == nil || !p.muted || a.Second.Load() || len(a.Tracks[1][1]) != len(dry) {
		t.Fatal(p.View().Content)
	}
	p.width, p.height = 56, 14
	panelView(t, p, "LUFS match", "Tone A", "BPM", "dBTP", "clips", "Low/Mid/High")
	sendLibrary(&p, 'u')
	gen := di.Generation.Load()
	sendLibrary(&p, 'z')
	if !a.Second.Load() || p.muted || di.Generation.Load() != gen || edited != p.ampState() {
		t.Fatal("comparison moved cursor or edited B")
	}
	sendLibrary(&p, tea.KeyEsc)
	if !p.controls.Muted() || di.Preview.Load() != nil || p.tone != nil || p.ampState() != edited || !p.ampUnsaved() {
		t.Fatal("comparison changed edit state")
	}
	di.Dry = dry[:1000]
	applyPackMessage(&p, sendLibrary(&p, 'z')())
	panelView(t, p, "No LUFS")
	sendLibrary(&p, tea.KeyEsc)
	if err := os.WriteFile(rig.Rig.Blocks[0].File, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	applyPackMessage(&p, sendLibrary(&p, 'z')())
	if !p.muted || p.tone != nil || di.Preview.Load() != nil || p.ampState() != edited {
		t.Fatal("failed render lost B")
	}
}
