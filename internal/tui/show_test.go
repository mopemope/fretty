package tui

import (
	"os"
	"reflect"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/library"
)

func showPanel(t *testing.T) (panel, *library.Session) {
	t.Helper()
	_, s, e := rigSlotPanel(t)
	ready, err := e.PrepareRig(nil)
	if err != nil {
		t.Fatal(err)
	}
	s.MIDIDevice = "test"
	return sessionPanel(ready, s), s
}

func showKeys(p *panel, keys ...rune) {
	for _, k := range keys {
		sendLibrary(p, k)
	}
}

func TestShowNameCursor(t *testing.T) {
	p, _ := showPanel(t)
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF6, 's')
	applyPackMessage(&p, tea.PasteMsg{Content: strings.Repeat("音", 33)})
	panelView(t, p, "max 96 bytes")
	showKeys(&p, 'A', 'B', 'C', tea.KeyLeft, tea.KeyLeft)
	panelView(t, p, "A▏BC")
	showKeys(&p, 'X')
	panelView(t, p, "AX▏BC")
	showKeys(&p, tea.KeyEsc, 's')
	applyPackMessage(&p, tea.PasteMsg{Content: strings.Repeat("音", 21) + "AB"})
	panelView(t, p, "音AB▏")
	showKeys(&p, tea.KeyLeft, tea.KeyLeft, 'X')
	panelView(t, p, "音X▏")
	showKeys(&p, tea.KeyHome, 'Y')
	panelView(t, p, "Y▏音")
	if p.show.text != "Y"+strings.Repeat("音", 21)+"XAB" {
		t.Fatal(p.show.text)
	}
}

func TestScenesAndSetlist(t *testing.T) {
	p, s := showPanel(t)
	original := p.controls
	showKeys(&p, tea.KeyF6, 's', 'c', tea.KeyEnter)
	panelView(t, p, "Scenes", "Saved locally")
	if p.sceneIndex() != 1 {
		t.Fatal(s.Show)
	}
	showKeys(&p, tea.KeyTab, 'a', '1', tea.KeyEnter, tea.KeyRight, 't')
	panelView(t, p, "Setlist", "Scene A", "121 BPM", "Drop D")
	showKeys(&p, tea.KeyEsc)
	v := p.controls.Settings()
	v.Blocks[0].InDB = -3
	v.Blocks[0].Mix = .5
	v.Master.Middle = 3
	v.FX.Delay = v.FX.WithDefaults().Delay
	v.FX.Delay.Enabled = true
	if err := p.controls.UpdateEffects(v); err != nil {
		t.Fatal(err)
	}
	p.output = -10
	p.publishGains()
	showKeys(&p, tea.KeyF6, tea.KeyDown, 's', 'l', tea.KeyEnter, tea.KeyTab, 'a', '2', tea.KeyEnter, '[')
	if len(s.Show.Songs) != 2 || s.Show.Songs[0].Name != "2" || s.Show.Songs[0].Scene != 2 {
		t.Fatal(s.Show.Songs, p.View().Content)
	}
	loaded := &library.Session{Catalog: s.Catalog}
	loaded.RestoreSelection()
	if loaded.ShowError != nil || !reflect.DeepEqual(s.Show, loaded.Show) {
		t.Fatal("show not restored", loaded.ShowError)
	}
	showKeys(&p, tea.KeyEsc, 'u', tea.KeyF7)
	if p.muted || p.sceneIndex() != 1 || p.controls != original {
		t.Fatal("scene switch changed stream")
	}
	showKeys(&p, tea.KeyF8)
	if p.controls.Settings() != v || p.output != -10 || p.controls.Muted() {
		t.Fatal("scene B")
	}
	sendHistoryKey(&p, 'z')
	if p.edits.pending != "ctrl+z" || p.sceneIndex() != 2 {
		t.Fatal("live gain confirmation")
	}
	sendHistoryKey(&p, 'z')
	if p.sceneIndex() != 1 {
		t.Fatal("undo scene")
	}
	applyPackMessage(&p, tea.KeyPressMsg{Mod: tea.ModCtrl, Code: tea.KeyRight})
	if p.sceneIndex() != 2 || s.SongIndex != 1 || p.muted {
		t.Fatal("first song", p.View().Content)
	}
	applyPackMessage(&p, tea.KeyPressMsg{Mod: tea.ModCtrl, Code: tea.KeyRight})
	if p.sceneIndex() != 1 || p.click.BPM != 121 || p.controls.DelayTempo() != 121 || p.set != 1 || p.target != guide {
		t.Fatal("song settings")
	}
	showKeys(&p, tea.KeyF6, 's')
	panelView(t, p, "Mute before editing")
	showKeys(&p, 'm', tea.KeyDelete, 'y')
	panelView(t, p, "Scene used by")
}

func TestSongRestart(t *testing.T) {
	for _, fail := range []bool{false, true} {
		p, s := showPanel(t)
		p.output = -12
		showKeys(&p, tea.KeyF6, 's', 'b', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyLeft, 't', tea.KeyEsc)
		other, _ := testLibrary(t)
		other.attachLibrary(s, other.rigSource)
		if fail {
			if err := os.WriteFile(p.rigSource.RigPath, []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		_, cmd := other.stepSong(1)
		if cmd == nil {
			t.Fatal("no worker")
		}
		result := cmd().(libraryResult)
		if fail && result.err == nil {
			t.Fatal("changed Rig accepted")
		}
		applyPackMessage(&other, result)
		if s.SongIndex != 0 || s.Click.BPM != 120 {
			t.Fatal("early song activation")
		}
		if fail {
			if s.Next != nil || s.PendingSong != 0 {
				t.Fatal("stale song")
			}
			continue
		}
		if s.Next == nil || !s.Next.Mono.Muted() {
			t.Fatal(result.err)
		}
		next := sessionPanel(s.Next, s)
		if next.output != -12 || next.click.BPM != 119 || next.set != 1 || s.SongIndex != 1 || s.PendingSong != 0 {
			t.Fatal("song handoff")
		}
	}
}

func TestMIDILearn(t *testing.T) {
	p, s := showPanel(t)
	midi := func(n, v byte) { applyPackMessage(&p, midiEvent{number: n, value: v, channel: 1}) }
	showKeys(&p, tea.KeyF6, tea.KeyTab, tea.KeyTab, ']')
	panelView(t, p, "MIDI Learn", "Channel 2")
	learn := func(a string, n byte) {
		t.Helper()
		sendLibrary(&p, tea.KeyHome)
		for _, x := range learnActions {
			if x == a {
				break
			}
			sendLibrary(&p, tea.KeyDown)
		}
		sendLibrary(&p, tea.KeyEnter)
		applyPackMessage(&p, midiEvent{number: 7, value: 127})
		if p.show.learned != nil {
			t.Fatal("wrong channel")
		}
		applyPackMessage(&p, midiEvent{program: a == learnProgram, number: n, value: 127, channel: 1})
		if p.show.learned == nil || !p.controls.Muted() {
			t.Fatal("no event")
		}
		sendLibrary(&p, 'y')
	}
	learn("Output", 31)
	showKeys(&p, tea.KeyRight, '-')
	learn("Delay", 30)
	sendLibrary(&p, 't')
	learn(learnProgram, 112)
	if len(s.Show.Bindings) != 2 || len(s.Show.Programs) != 1 || p.output != p.rigSource.OutputDB {
		t.Fatal(s.Show)
	}
	showKeys(&p, tea.KeyEsc)
	midi(7, 127)
	if p.output != p.rigSource.OutputDB {
		t.Fatal("old binding")
	}
	midi(31, 0)
	if p.output != -29 {
		t.Fatal(p.output)
	}
	midi(31, 127)
	if p.output != -1 {
		t.Fatal(p.output)
	}
	midi(30, 127)
	if p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("held learning event")
	}
	midi(30, 0)
	midi(30, 127)
	midi(30, 127)
	midi(30, 0)
	if !p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("toggle")
	}
	midi(30, 127)
	if p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("second press")
	}
	cmd := applyPackMessage(&p, midiEvent{program: true, number: 112, channel: 1})
	if cmd == nil {
		t.Fatal("custom program")
	}
	result := cmd().(libraryResult)
	if result.err != nil || result.next.Preset.RigPath != p.rigSource.RigPath {
		t.Fatal(result.err)
	}
}

func TestShowInterruption(t *testing.T) {
	p, s := showPanel(t)
	showKeys(&p, tea.KeyF6, 's', 'x')
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	sendLibrary(&p, 'u')
	if !p.controls.Muted() || p.show != nil || !strings.Contains(p.inputNotice, "interrupted") || len(s.Show.Banks) != 0 {
		t.Fatal("unsafe text interruption")
	}
}

func TestShowHeldPedals(t *testing.T) {
	p, s := showPanel(t)
	s.Show.Bindings = []library.Binding{
		{Action: "Delay", CC: 30},
		{Action: "Chorus", CC: 31},
		{Action: "Scene A", CC: 32, Toggle: true},
	}
	showKeys(&p, tea.KeyF6, 's', 'a', tea.KeyEnter, tea.KeyEsc)
	midi := func(n, v byte) { applyPackMessage(&p, midiEvent{number: n, value: v}) }
	midi(30, 127)
	if !p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("press")
	}
	showKeys(&p, tea.KeyF6)
	midi(30, 0)
	if p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("release lost inside Show")
	}
	midi(31, 127)
	midi(32, 127)
	showKeys(&p, tea.KeyEsc)
	fx := p.controls.Settings()
	fx.FX.Chorus = fx.FX.WithDefaults().Chorus
	fx.FX.Chorus.Enabled = true
	if err := p.controls.UpdateEffects(fx); err != nil {
		t.Fatal(err)
	}
	midi(31, 0)
	midi(32, 0)
	if !p.controls.Settings().FX.Chorus.Enabled {
		t.Fatal("unpaired release changed sound")
	}
}

func TestShowMIDIProtection(t *testing.T) {
	p, s := showPanel(t)
	s.ShowError = os.ErrPermission
	out := p.output
	applyPackMessage(&p, midiEvent{number: 7, value: 127})
	if cmd := applyPackMessage(&p, midiEvent{program: true}); cmd != nil || p.output != out {
		t.Fatal("invalid show used default MIDI")
	}
	panelView(t, p, "MIDI disabled")
	s.ShowError = nil
	showKeys(&p, tea.KeyF6, tea.KeyTab, tea.KeyTab, tea.KeyEnter)
	applyPackMessage(&p, midiEvent{number: 123})
	if p.show.learned != nil {
		t.Fatal("learned channel mode")
	}
	applyPackMessage(&p, midiEvent{number: ccDrums, value: 127})
	panelView(t, p, "replaces Drums")
	showKeys(&p, 'y', tea.KeyEsc)
	if !strings.Contains(p.midiHint(), "MIDI Learn") {
		t.Fatal("factory hints after reassignment")
	}
	s.Show.Bindings = []library.Binding{{Action: "Output", CC: 9, Low: out, High: out + 1}}
	p.edits.undo = []*ampState{{}}
	applyPackMessage(&p, midiEvent{number: 9, value: 5})
	if len(p.edits.undo) != 1 {
		t.Fatal("same gain cleared undo")
	}
}

func TestShowDraftAndInactiveGain(t *testing.T) {
	p, s := showPanel(t)
	p.rig.Blocks[0].File += ".other"
	showKeys(&p, tea.KeyF6, 's', 'b', tea.KeyEnter)
	panelView(t, p, "Save and scan")
	showKeys(&p, tea.KeyTab, 'a')
	panelView(t, p, "Save and scan")
	showKeys(&p, tea.KeyTab)
	p.show.row = 5
	sendLibrary(&p, tea.KeyEnter)
	if p.show.learning || p.show.naming != "" || len(s.Show.Banks) != 0 {
		t.Fatal("registered a changed draft")
	}
	p, s = showPanel(t)
	p.output--
	p.swapMemory()
	showKeys(&p, tea.KeyF6, 's', 'b', tea.KeyEnter, tea.KeyEsc)
	if len(s.Show.Banks) != 1 || p.canLeaveSound() {
		t.Fatal("discarded inactive gain")
	}
}

func TestShowPlayOnlyPress(t *testing.T) {
	p, s := showPanel(t)
	s.Show.Bindings = []library.Binding{{Action: "Record", CC: 35, Toggle: true}}
	p.recorder = &testRecorder{}
	showKeys(&p, 'u')
	applyPackMessage(&p, midiEvent{number: 35, value: 127})
	showKeys(&p, tea.KeyF12)
	applyPackMessage(&p, midiEvent{number: 35, value: 0})
	if !p.playingView() || p.take.Busy() {
		t.Fatal("release started recording")
	}
	applyPackMessage(&p, midiEvent{number: 35, value: 127})
	if !p.take.Busy() {
		t.Fatal("play press ignored")
	}
}

func TestShowSongNeedsCapturedSound(t *testing.T) {
	p, s := showPanel(t)
	showKeys(&p, tea.KeyF6, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyEsc)
	if len(s.Show.Songs) != 1 || s.Show.Songs[0].Scene != 0 {
		t.Fatal("saved Rig not recognized")
	}
	v := p.controls.Settings()
	v.Pitch.Semitones, v.Pitch.Mix = -7, 1
	if err := p.controls.UpdateEffects(v); err != nil {
		t.Fatal(err)
	}
	p.markAmpClean()
	showKeys(&p, tea.KeyF6, tea.KeyTab, 'a')
	panelView(t, p, "Store a scene first")
}

func TestSongPedalReleaseWhileNaming(t *testing.T) {
	p, s := showPanel(t)
	s.Show.Bindings = []library.Binding{{Action: "Delay", CC: 30}}
	applyPackMessage(&p, midiEvent{number: 30, value: 127})
	showKeys(&p, tea.KeyF6, 's', 'd', tea.KeyEnter, tea.KeyTab, 'a')
	applyPackMessage(&p, midiEvent{number: 30})
	showKeys(&p, 'x', tea.KeyEnter, tea.KeyEsc)
	if len(s.Show.Songs) != 1 || s.Show.Songs[0].Scene != 1 || p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("lost initial selection")
	}
	applyPackMessage(&p, midiEvent{number: 30, value: 127})
	applyPackMessage(&p, midiLost{})
	if p.holdsSwitch() || p.controls.Settings().FX.Delay.Enabled {
		t.Fatal("stuck switch after disconnect")
	}
}

func TestSongLiveHandoff(t *testing.T) {
	p, s := showPanel(t)
	showKeys(&p, tea.KeyF6, 's', 'a', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyRight, tea.KeyEsc)
	_, live := livePanel(t, true)
	s.Evaluate = live.Evaluate
	s.Show.Bindings = []library.Binding{{Action: "Next song", CC: 40, Toggle: true}}
	other, _ := testLibrary(t)
	other.attachLibrary(s, other.rigSource)
	sendLibrary(&other, 'u')
	load := applyPackMessage(&other, midiEvent{number: 40, value: 127})
	if load == nil {
		t.Fatal("no song preparation")
	}
	result := load().(libraryResult)
	applyPackMessage(&other, result)
	if other.browser.poll == nil || s.SongIndex != 0 || other.click.BPM != 120 || result.fade.Mono.DelayTempo() != 121 {
		t.Fatal("handoff before ack", result.err)
	}
	applyPackMessage(&other, meterTick{})
	if other.muted || s.SongIndex != 1 || other.click.BPM != 121 || other.controls.DelayTempo() != 121 || other.sceneIndex() != 1 {
		t.Fatal("live handoff")
	}
	other.click.BPM = 115
	applyPackMessage(&other, midiEvent{number: 40, value: 0})
	if other.click.BPM != 121 {
		t.Fatal("lost toggle after fade")
	}
}
