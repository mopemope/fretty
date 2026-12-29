package tui

import (
	"context"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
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

func customShowPanel(t *testing.T, edit func(*config.Preset)) (panel, *library.Session) {
	t.Helper()
	p, s := testLibrary(t)
	q := p.currentPreset()
	edit(&q)
	if err := library.SaveAs(s.Dir, "show.json", q); err != nil {
		t.Fatal(err)
	}
	if err := s.IncludeSaved("show.json"); err != nil {
		t.Fatal(err)
	}
	ready, err := s.Entries[len(s.Entries)-1].PrepareRig(nil)
	if err != nil {
		t.Fatal(err)
	}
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
		if next.otherOutput != p.otherOutput {
			t.Fatalf("scene overwrote the Rig's implicit second output gain: got %d, want %d", next.otherOutput, p.otherOutput)
		}
	}
}

func TestSceneInactiveAmpGain(t *testing.T) {
	p, s := showPanel(t)
	showKeys(&p, '2', tea.KeyRight, tea.KeyEnter, 'a', tea.KeyLeft,
		tea.KeyF6, 's', 'b', tea.KeyEnter, tea.KeyTab, 'a', '1', tea.KeyEnter, tea.KeyEsc)
	if len(s.Show.Banks) != 1 || len(s.Show.Songs) != 1 {
		t.Fatal("scene or song missing")
	}
	scene := s.Show.Banks[0].Slots[0]
	if got := scene.Edit.Blocks[0].AmpGain; got != (dsp.AmpGain{DB: -1}) {
		t.Errorf("scene captured the other gain: %+v", got)
	}
	if p.leaveSoundWarning() == "" {
		t.Error("switching Rigs would discard the unsaved A gain")
	}
	// Earlier versions stored the inactive gain too. It must neither
	// affect the matching scene nor replace a later edit to that gain.
	g := &scene.Edit.Blocks[0].AmpGain
	g.OtherDB, g.OtherCompensate = 1, true
	showKeys(&p, 'a', '2', tea.KeyRight, tea.KeyEnter, 'a')
	if p.sceneIndex() != 1 {
		t.Error("changing A hid the matching B sound")
	}
	showKeys(&p, '2', tea.KeyLeft, tea.KeyF7)
	want := dsp.AmpGain{DB: -1, OtherDB: 2}
	if got := p.controls.Settings().Blocks[0].AmpGain; got != want {
		t.Errorf("scene recall changed A: %+v", got)
	}
	sendHistoryKey(&p, 'z')
	if got := p.controls.Settings().Blocks[0].AmpGain; got.DB != -2 || got.OtherDB != 2 {
		t.Errorf("undo changed A: %+v", got)
	}
	applyPackMessage(&p, tea.KeyPressMsg{Mod: tea.ModCtrl, Code: tea.KeyRight})
	if got := p.controls.Settings().Blocks[0].AmpGain; got != want || s.SongIndex != 1 {
		t.Errorf("song recall changed A or failed to advance: %+v, song %d", got, s.SongIndex)
	}
	if g.OtherDB != 1 || !g.OtherCompensate {
		t.Fatal("recall edited the saved scene")
	}
}

func TestSceneLeaveAfterGainSwap(t *testing.T) {
	p, s := customShowPanel(t, func(q *config.Preset) {
		q.GainMemory = config.GainMemory{Active: "B", OtherOutput: -12}
		q.Rig.Blocks[0].AmpGain = dsp.AmpGain{DB: -1, OtherDB: 1, OtherCompensate: true}
	})
	showKeys(&p, 'a', tea.KeyF6, 's', 'a', tea.KeyEnter, tea.KeyEsc)
	if p.leaveSoundWarning() != "" {
		t.Fatal("unchanged B blocked a song switch after recalling A")
	}
	showKeys(&p, 'a', '2', tea.KeyEnter, 'a')
	if p.sceneIndex() != 1 || p.leaveSoundWarning() == "" {
		t.Fatal("the inactive B trim needs saving even when A still matches")
	}
	// A different Rig loading this scene must keep the destination's A,
	// even if an old scene contains a conflicting copy of the other gain.
	s.Show.Banks[0].Slots[0].Edit.Blocks[0].AmpGain.OtherDB = 5
	s.Show.Songs = []library.Song{{Name: "Lead", Rig: p.rigRef(), Scene: 1, BPM: 120}}
	other, _ := testLibrary(t)
	other.attachLibrary(s, other.rigSource)
	_, cmd := other.stepSong(1)
	if cmd == nil {
		t.Fatal("missing song worker")
	}
	result := cmd().(libraryResult)
	if result.err != nil {
		t.Fatal(result.err)
	}
	applyPackMessage(&other, result)
	next := sessionPanel(s.Next, s)
	g := next.controls.Settings().Blocks[0].AmpGain
	if !next.memoryB || next.otherOutput != -12 || g.OtherDB != 1 || !g.OtherCompensate || next.leaveSoundWarning() != "" {
		t.Fatalf("wrong destination memory: B=%t, output=%d, gain=%+v", next.memoryB, next.otherOutput, g)
	}
}

func TestSceneLeaveAfterLibraryApply(t *testing.T) {
	for _, stage := range []bool{false, true} {
		p, s := showPanel(t)
		showKeys(&p, tea.KeyF6, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyEsc)
		if stage {
			showKeys(&p, '2', tea.KeyRight)
		} else {
			p.output--
			p.publishGains()
		}
		showKeys(&p, 'a', 'i')
		cmd := sendLibrary(&p, 'p')
		if cmd == nil {
			t.Fatal("missing Apply worker")
		}
		applyPackMessage(&p, cmd())
		next := sessionPanel(s.Next, s)
		for _, store := range []bool{false, true} {
			if store {
				showKeys(&next, tea.KeyF6, 's', 'b', tea.KeyEnter, tea.KeyEsc)
			}
			cmd := applyPackMessage(&next, tea.KeyPressMsg{Mod: tea.ModCtrl, Code: tea.KeyRight})
			if cmd != nil || s.SongIndex != 0 || !strings.Contains(next.saveNotice, "Gain A/B") {
				t.Fatalf("unprotected A after Apply (stage=%t, scene=%t): %q", stage, store, next.saveNotice)
			}
		}
	}
}

func TestSongProtectsEditedBMatchingSavedA(t *testing.T) {
	p, s := customShowPanel(t, func(q *config.Preset) {
		q.Rig.Blocks[0].AmpGain.OtherDB = 1
	})
	showKeys(&p, tea.KeyF6, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyEsc)
	if p.leaveSoundWarning() != "" {
		t.Fatal("unchanged saved Rig blocked")
	}
	showKeys(&p, 'a', '2', tea.KeyLeft)
	if !p.memoryB || p.controls.Settings().Blocks[0].AmpGain != (dsp.AmpGain{}) {
		t.Fatal("expected edited B to sound like saved A")
	}
	if p.leaveSoundWarning() == "" {
		t.Error("unsaved B would be discarded")
	}
	sendLibrary(&p, 'i')
	cmd := sendLibrary(&p, 'p')
	if cmd == nil {
		t.Fatal("missing Apply worker")
	}
	applyPackMessage(&p, cmd())
	next := sessionPanel(s.Next, s)
	if next.leaveSoundWarning() == "" {
		t.Error("unsaved B would be discarded after Apply")
	}
}

func TestSceneInvalidBankDoesNotAdvance(t *testing.T) {
	p, s := customShowPanel(t, func(q *config.Preset) {
		pedal := q.Rig.Blocks[0]
		pedal.ID, pedal.Role = "pedal", "pedal"
		q.Rig.Blocks = append(q.Rig.Blocks, pedal)
	})
	showKeys(&p, tea.KeyF6, 's', 'a', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyRight, 't', tea.KeyEsc)
	bank := &s.Show.Banks[0]
	for _, count := range []int{1, 2} {
		bank.Count = count
		if count == 2 {
			bank.Slots[0].Edit.Blocks[1].AmpGain.OtherDB = 3
		}
		if p.sceneIndex() != 0 {
			t.Errorf("invalid scene matched, count=%d", count)
		}
		applyPackMessage(&p, tea.KeyPressMsg{Mod: tea.ModCtrl, Code: tea.KeyRight})
		if s.SongIndex != 0 || p.click.BPM != 120 || p.set != 0 {
			t.Errorf("invalid scene advanced, count=%d: %s", count, p.saveNotice)
		}
	}
}

func TestMIDILearnShiftedPlus(t *testing.T) {
	p, s := showPanel(t)
	showKeys(&p, tea.KeyF6, tea.KeyTab, tea.KeyTab)
	for _, action := range []string{"Delay Mix", "Chorus Mix", "Chorus Depth", "Amp Gain", "Drive Mix", "Tremolo Depth"} {
		p.show.row = slices.Index(learnActions, action)
		if p.show.row < 0 {
			t.Fatal("missing action", action)
		}
		b, _ := s.Show.Binding(action)
		b.CC = 30
		s.Show.Bindings = []library.Binding{b}
		for _, code := range []rune{';', '='} {
			applyPackMessage(&p, tea.KeyPressMsg{Code: code, Mod: tea.ModShift, Text: "+"})
			b.High++
			if got, _ := s.Show.Binding(action); got != b {
				t.Fatalf("%s Shift+%c: got %+v, want %+v", action, code, got, b)
			}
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

func TestMIDILearnDisconnected(t *testing.T) {
	p, s := showPanel(t)
	showKeys(&p, tea.KeyF6, tea.KeyTab, tea.KeyTab, tea.KeyEnter)
	applyPackMessage(&p, midiEvent{number: 33, value: 127})
	if p.show.learned == nil {
		t.Fatal("missing Learn candidate")
	}
	applyPackMessage(&p, midiLost{})
	showKeys(&p, 'y', tea.KeyEsc)
	output := p.output
	applyPackMessage(&p, midiEvent{number: 7, value: 127})
	if len(s.Show.Bindings) != 0 || p.output != output {
		t.Fatal("applied a pending assignment or gain after disconnect")
	}
	showKeys(&p, tea.KeyF6, tea.KeyTab, tea.KeyTab, tea.KeyEnter)
	if p.show.learning || p.show.learned != nil || p.show.confirm != "" {
		t.Fatal("waiting for a disconnected MIDI device")
	}
	panelView(t, p, "MIDI unavailable")
}

func TestMIDILossDuringSceneConfirmation(t *testing.T) {
	p, _ := showPanel(t)
	showKeys(&p, tea.KeyF6, 's', 'A', tea.KeyEnter, tea.KeyDelete)
	applyPackMessage(&p, midiLost{})
	panelView(t, p, "Delete?")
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
	if len(s.Show.Banks) != 1 || p.leaveSoundWarning() == "" {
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

func TestDriveSceneBeforeGainMemory(t *testing.T) {
	p, _ := showPanel(t)
	p.otherInput, p.otherOutput = 1, 11
	showKeys(&p, 'u')
	e := p.controls.Settings()
	e.FX.Drive = dsp.Drive{Enabled: true, GainDB: 30, ToneHz: 16000, Mix: 100}
	if err := p.controls.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	before := p.ampState()
	showKeys(&p, 'a')
	if p.ampState() != before || !strings.Contains(p.saveNotice, "Mute") {
		t.Fatal("pending Drive edit allowed Gain A/B", p.saveNotice)
	}
	showKeys(&p, 'm', 'a')
	if p.input != 1 || p.output != 11 {
		t.Fatal("muted swap")
	}
}

func TestSongLiveHandoff(t *testing.T) {
	p, s := showPanel(t)
	showKeys(&p, tea.KeyF6, 's', 'a', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyRight, tea.KeyEsc)
	_, live := livePanel(t, true)
	s.Evaluate = func(ctx context.Context, from config.Preset, next *library.Ready) (*library.Fade, error) {
		if bpm := next.Mono.DelayTempo(); bpm != 121 {
			t.Errorf("tempo at admission = %d, want next song's 121", bpm)
		}
		return live.Evaluate(ctx, from, next)
	}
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
