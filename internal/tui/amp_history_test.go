package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func sendHistoryKey(p *panel, key rune) {
	applyPackMessage(p, tea.KeyPressMsg{Code: key, Mod: tea.ModCtrl})
}

func TestAmpHistoryRepeat(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	sendLibrary(&p, '2')
	sendLibrary(&p, tea.KeyRight)
	for range 3 {
		applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyRight, IsRepeat: true})
	}
	if p.demoKnobs.db[1] != 6 {
		t.Fatal(p.demoKnobs)
	}
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Undo Bass +6 → +2 dB", "Muted", "q Quit")
	checkUnsaved(t, p, false)
	sendHistoryKey(&p, 'y')
	panelView(t, p, "Redo Bass +2 → +6 dB")
	checkUnsaved(t, p, true)
	sendLibrary(&p, 's')
	sendLibrary(&p, 'y')
	sendHistoryKey(&p, 'z')
	checkUnsaved(t, p, true)
	sendHistoryKey(&p, 'y')
	checkUnsaved(t, p, false)
	sendHistoryKey(&p, 'z')
	sendLibrary(&p, tea.KeyLeft)
	sendHistoryKey(&p, 'y')
	panelView(t, p, "Nothing to redo")
	if p.demoKnobs.db[1] != 1 {
		t.Fatal(p.demoKnobs)
	}
}

func TestAmpHistorySettings(t *testing.T) {
	p := dirtyAmp(t)
	sendHistoryKey(&p, 'z')
	checkUnsaved(t, p, false)
	if in, out := p.controls.GainTargets(); in != 0 || out != 0 {
		t.Fatal(in, out)
	}
	for _, keys := range [][]rune{{'a'}, {'1', tea.KeyEnter}, {'2', tea.KeyRight}, {'6'}, {'x', tea.KeyRight}, {tea.KeyTab, tea.KeyLeft}, {tea.KeyTab, tea.KeyLeft}, {tea.KeyEsc, tea.KeyEnter, tea.KeyUp}, {' '}} {
		before, mem := p.controls.Settings(), p.savedGainMemory()
		for _, k := range keys {
			sendLibrary(&p, k)
		}
		after, newMem := p.controls.Settings(), p.savedGainMemory()
		if before == after && mem == newMem {
			t.Fatal(keys, p.View().Content)
		}
		sendHistoryKey(&p, 'z')
		if p.controls.Settings() != before || p.savedGainMemory() != mem || !p.controls.Muted() {
			t.Fatal(keys, p.View().Content)
		}
		sendHistoryKey(&p, 'y')
		if p.controls.Settings() != after || p.savedGainMemory() != newMem {
			t.Fatal(keys, p.View().Content)
		}
	}
}

func TestAmpHistoryLiveGain(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	sendLibrary(&p, 'u')
	sendLibrary(&p, tea.KeyLeft)
	for range 11 {
		applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyLeft, IsRepeat: true})
	}
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Ctrl+Z again to raise gain", "q Quit")
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl, IsRepeat: true})
	if p.input != -12 || p.muted {
		t.Fatal(p.View().Content)
	}
	p.edits.until = time.Time{}
	sendHistoryKey(&p, 'z')
	if p.input != -12 {
		t.Fatal("accepted expired confirmation")
	}
	sendLibrary(&p, tea.KeyDown)
	sendHistoryKey(&p, 'z')
	if p.input != -12 {
		t.Fatal("accepted interrupted confirmation")
	}
	sendHistoryKey(&p, 'z')
	if p.input != 0 || p.muted || !p.outputSelected {
		t.Fatal(p.View().Content)
	}
	sendHistoryKey(&p, 'y')
	if p.input != -12 {
		t.Fatal(p.View().Content)
	}
	sendLibrary(&p, 'm')
	sendHistoryKey(&p, 'z')
	if p.input != 0 || !p.controls.Muted() {
		t.Fatal(p.View().Content)
	}
}

func TestAmpHistoryIsolation(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	sendLibrary(&p, tea.KeyLeft)
	panelView(t, p, "Ctrl+Z Undo")
	for _, key := range []rune{'?', tea.KeyF1, 'o', 's', 'q'} {
		sendLibrary(&p, key)
		sendHistoryKey(&p, 'z')
		if p.input != -1 {
			t.Fatal(key, p.View().Content)
		}
		sendLibrary(&p, tea.KeyEsc)
	}
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Ctrl+Y Redo")
	for _, key := range []rune{'o', tea.KeyDown, tea.KeyEnter} {
		sendLibrary(&p, key)
	}
	sendHistoryKey(&p, 'y')
	panelView(t, p, "Nothing to redo")
	if p.input != 0 || p.ampUnsaved() {
		t.Fatal(p.View().Content)
	}
}

func TestAmpHistoryLimit(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	for i := range maxAmpEdits + 1 {
		sendLibrary(&p, []rune{tea.KeyRight, tea.KeyLeft}[i%2])
	}
	for range maxAmpEdits {
		sendHistoryKey(&p, 'z')
	}
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Nothing to undo")
	if p.input != 1 {
		t.Fatal(p.View().Content)
	}
	for range maxAmpEdits {
		sendHistoryKey(&p, 'y')
	}
	if len(p.edits.undo) != maxAmpEdits || len(p.edits.redo) != 0 {
		t.Fatal("lost bounded history")
	}
}

func TestAmpHistoryRigAndMIDI(t *testing.T) {
	p, _ := testLibrary(t)
	for _, page := range []int{1, 2, 3, 4} {
		p.goPage(page)
		p.field = 1
		if page == 3 {
			p.field = 2
		}
		before := p.controls.Settings()
		sendLibrary(&p, tea.KeyRight)
		after := p.controls.Settings()
		if before == after {
			t.Fatal(page, p.View().Content)
		}
		sendHistoryKey(&p, 'z')
		panelView(t, p, "Undo")
		if p.controls.Settings() != before {
			t.Fatal(page, p.View().Content)
		}
		sendHistoryKey(&p, 'y')
		if p.controls.Settings() != after {
			t.Fatal(page, p.View().Content)
		}
	}
	p.goPage(0)
	applyPackMessage(&p, midiEvent{number: 7, value: 0})
	sendHistoryKey(&p, 'z')
	if p.output != dsp.MinGainDB {
		t.Fatal(p.View().Content)
	}
	panelView(t, p, "Nothing to undo")
}

// A dry signal at unity with no effects is exactly representable. Undo
// must publish the restored pair before the first unmuted sample.
func TestAmpHistorySignal(t *testing.T) {
	var mono dsp.Mono
	p := newPanel(&mono.Controls, "Dry", config.Preset{})
	p.width, p.height = 80, 24
	sendLibrary(&p, tea.KeyLeft)
	for range 19 {
		applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyLeft, IsRepeat: true})
	}
	for _, step := range []struct {
		key  rune
		want float32
	}{{'z', .5}, {'y', .05}} {
		sendHistoryKey(&p, step.key)
		sendLibrary(&p, 'u')
		buf := []float32{.5, 0, -.5}
		if !mono.Process(buf, buf) || buf[0] != step.want || buf[1] != 0 || buf[2] != -step.want {
			t.Fatal(buf)
		}
		sendLibrary(&p, 'm')
	}
}

func TestAmpHistoryRejectedEdit(t *testing.T) {
	p := dirtyAmp(t)
	current := p.ampState()
	target := p.edits.undo[0]
	original := target.edit
	target.edit.Blocks[0].Mix = 2
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Undo failed")
	if p.ampState() != current || len(p.edits.undo) != 1 || len(p.edits.redo) != 0 {
		t.Fatal("rejection changed sound or history")
	}
	target.edit = original
	sendHistoryKey(&p, 'z')
	checkUnsaved(t, p, false)
	sendLibrary(&p, '0') // Already at unity.
	sendHistoryKey(&p, 'y')
	if p.ampState() != current {
		t.Fatal("reset at unity lost redo")
	}
}

func TestToneDown(t *testing.T) {
	p := dirtyAmp(t)
	sendHistoryKey(&p, 'z')
	for _, semi := range []int{-1, -2, 0} {
		sendLibrary(&p, 'j')
		applyPackMessage(&p, tea.KeyPressMsg{Code: 'j', IsRepeat: true})
		want := dsp.Pitch{Semitones: semi}
		if semi != 0 {
			want.Mix = 1
		}
		if got := p.ampSnapshot().Rig.Pitch; got != want {
			t.Fatalf("saved %+v want %+v", got, want)
		}
		checkUnsaved(t, p, semi != 0)
	}
	sendHistoryKey(&p, 'z')
	panelView(t, p, "j↓Full", "Unsaved", "u Unmute")
	if p.controls.Settings().Pitch.Semitones != -2 {
		t.Fatal("undo")
	}
}

func TestToneDownHints(t *testing.T) {
	p := dirtyAmp(t)
	sendHistoryKey(&p, 'z')
	for range 2 {
		for _, step := range []string{"Off", "Half", "Full"} {
			p.width, p.height = 38, 10
			panelView(t, p, "j↓"+step, "u Unmute", "? Help", "POST")
			sendLibrary(&p, '?')
			panelView(t, p, "Half → Full → Off", "E → E♭", "E → D")
			sendLibrary(&p, '?')
			p.width, p.height = 80, 24
			panelView(t, p, "j Tone Down  "+step)
			sendLibrary(&p, 'j')
		}
		sendLibrary(&p, tea.KeyF12)
	}
}

func TestToneDownRig(t *testing.T) {
	p, _ := testLibrary(t)
	p.width, p.height = 100, 24
	sendLibrary(&p, 'u')
	sendLibrary(&p, 'j')
	if p.controls.Muted() || p.currentPreset().Rig.Pitch != (dsp.Pitch{Semitones: -1, Mix: 1}) {
		t.Fatal("live pitch")
	}
	sendLibrary(&p, 'b')
	if strings.Contains(panelView(t, p, "Dry BYPASS"), "j Tone Down") {
		t.Fatal("inactive shortcut during bypass")
	}
	sendLibrary(&p, '?')
	if strings.Contains(panelView(t, p, "b Resume Rig"), "Tone Down") {
		t.Fatal("inactive shortcut in help")
	}
	sendLibrary(&p, '?')
	sendLibrary(&p, 'j')
	if p.controls.Settings().Pitch.Semitones != -1 {
		t.Fatal("edited bypass")
	}
	sendLibrary(&p, 'b')
	edit := p.controls.Settings()
	edit.Pitch = dsp.Pitch{Semitones: -2, Mix: .5}
	if err := p.controls.UpdateEffects(edit); err != nil {
		t.Fatal(err)
	}
	sendLibrary(&p, 'j')
	if p.controls.Settings() != edit || strings.Contains(panelView(t, p), "j Tone Down") {
		t.Fatal("Tone Down available over custom mix")
	}
}
