package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/practice"
)

func TestPracticeQuitGuard(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyRight, 'a', tea.KeyRight, 'b', '-', 'g', '1', 'A', tea.KeyEnter, tea.KeyTab)
	panelView(t, p, "Practice *")
	showKeys(&p, 'u', 'q')
	panelView(t, p, "Unsaved Practice", "Muted", "Quit?", "s Save", "d Discard", "Esc Cancel")
	if p.quitting || !p.muted || !p.controls.Muted() {
		t.Fatal("quit without confirmation or left audio live")
	}
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'd', IsRepeat: true})
	showKeys(&p, tea.KeyEsc)
	if !p.practicing() || p.practice.sections[0] == nil || p.quitting {
		t.Fatal("cancel discarded edits")
	}
	showKeys(&p, tea.KeyEsc, 'q', 's')
	v, err := library.LoadPractice(p.practice.track)
	if !p.quitting || err != nil || v == nil || v.Sections[0] == nil || v.Sections[0].Name != "A" || v.Settings != p.practice.settings {
		t.Fatal("quit before saving Practice", err, v)
	}
}

func TestPracticeChangedValues(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, tea.KeyRight, 'b', '1', 'A', tea.KeyEnter, 's', tea.KeyDelete, '1')
	panelView(t, p, "Practice *")
	showKeys(&p, '1', 'A', tea.KeyEnter, '-', '+', tea.KeyLeft, tea.KeyUp)
	if strings.Contains(p.View().Content, "Practice *") {
		t.Fatal("restoring all values, seeking or guitar gain marked Practice dirty")
	}
	showKeys(&p, '.', 'q', 'd')
	panelView(t, p, "Unsaved changes", "Output")
	showKeys(&p, tea.KeyEsc, 'q')
	panelView(t, p, "Unsaved Practice")
	showKeys(&p, 's', 'd')
	if !p.quitting {
		t.Fatal("could not save Practice and discard Amp")
	}
}

func TestPracticeReopenGuard(t *testing.T) {
	p, _ := practiceScreen(t)
	path := practiceWAV(t, 48000)
	openPracticeWAV(t, &p, path)
	track := p.practice.track
	showKeys(&p, '-', 'o')
	applyPackMessage(&p, tea.PasteMsg{Content: path})
	showKeys(&p, tea.KeyEnter, tea.KeyEsc)
	if p.practice.track != track || p.practice.settings.Speed != 95 || p.practice.job != nil {
		t.Fatal("canceled open lost the WAV or edits")
	}
	sendLibrary(&p, 'o')
	applyPackMessage(&p, tea.PasteMsg{Content: filepath.Join(t.TempDir(), "missing.wav")})
	showKeys(&p, tea.KeyEnter)
	load := sendLibrary(&p, 'd')
	if load == nil {
		t.Fatal("did not resume open")
	}
	applyPackMessage(&p, load())
	panelView(t, p, "Practice *", "s Save")
	if p.practice.track != nil || !p.muted || p.practice.player.Status().Playing {
		t.Fatal("failed open kept the previous track armed")
	}
	sendLibrary(&p, 's')
	openPracticeWAV(t, &p, path)
	if p.practice.settings.Speed != 95 {
		t.Fatal("could not recover prior draft after failed open")
	}
}

func TestPracticeWarningsAndTransport(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	p.width, p.height = 38, 10
	p.held.Input = 1
	showKeys(&p, tea.KeyRight, 'b', 'u')
	panelView(t, p, "Stopped", "CLIP PRE held", "m Mute", "Esc Back", "Shift+X Clear peaks", "d Delay fixed")
	sendLibrary(&p, 'd')
	panelView(t, p, "Stopped", "CLIP PRE held", "m Mute", "Esc Back", "d Follow on")
	cmd := sendLibrary(&p, ' ')
	panelView(t, p, "Preparing", "CLIP PRE held", "m Cancel", "Esc Back")
	applyPackMessage(&p, cmd())
	panelView(t, p, "Playing", "Pass 1", "CLIP PRE held")
	showKeys(&p, ' ', tea.KeyTab)
	panelView(t, p, "Paused", "CLIP PRE held", "Space", "m Mute", "Esc Back")
	p.current.Input = 1
	showKeys(&p, 'c')
	applyPackMessage(&p, sendLibrary(&p, ' ')())
	panelView(t, p, "Count-in", "CLIP PRE now", "m Mute", "Esc Back")
	showKeys(&p, ' ')
	panelView(t, p, "Paused", "CLIP PRE now")
	before := p.practice.settings
	sendLibrary(&p, 'X')
	if p.practice.settings != before || !p.practice.player.Status().Paused || strings.Contains(p.View().Content, "CLIP") {
		t.Fatal("clearing peaks reset the loop or playback", p.View().Content)
	}
	p.held.Output = 1
	panelView(t, p, "Paused", "CLIP POST held")
	if text := p.practiceWarning(practice.Status{Limited: true}); !strings.Contains(text, "CLIP POST held · LIMIT") {
		t.Fatal("backing limit hidden by held peak", text)
	}
	p.clearPeaks()
	if text := p.practiceWarning(practice.Status{Limited: true}); !strings.Contains(text, "LIMIT") || strings.Contains(text, "CLIP") {
		t.Fatal("backing limit mislabeled", text)
	}
}

func TestPracticeInterruptPrompt(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	for _, interrupt := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 30, Height: 9}} {
		showKeys(&p, '-', 'q')
		applyPackMessage(&p, interrupt)
		applyPackMessage(&p, tea.FocusMsg{})
		applyPackMessage(&p, tea.WindowSizeMsg{Width: 38, Height: 10})
		if p.confirm != nil || p.quitting || !p.muted || p.practicing() {
			t.Fatal("interrupted question survived", p.View().Content)
		}
		sendHistoryKey(&p, 'p')
		panelView(t, p, "Practice *", "Stopped")
	}
	sendHistoryKey(&p, 'c')
	if !p.quitting || !p.muted {
		t.Fatal("forced quit did not stop")
	}
}

func TestPracticeSongGuard(t *testing.T) {
	p, s := practiceScreen(t)
	showKeys(&p, tea.KeyF6, 's', 'c', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, 'a', 'y', tea.KeyEnter, tea.KeyHome, tea.KeyEnter)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, '-', tea.KeyEsc, tea.KeyF6, tea.KeyTab, ']', 'r', 'A', tea.KeyEnter, tea.KeyLeft)
	panelView(t, p, "Unsaved Practice", "Change song BPM?")
	showKeys(&p, tea.KeyEsc, tea.KeyEsc)
	sendHistoryKey(&p, tea.KeyRight)
	panelView(t, p, "Unsaved Practice", "Load song?")
	if s.SongIndex != 2 {
		t.Fatal("song changed before prompt")
	}
	sendLibrary(&p, 's')
	if s.SongIndex != 1 || s.Show.Songs[1].Practice == nil || s.Show.Songs[1].Practice.Settings.Speed != 95 || s.Show.Songs[0].Practice != nil {
		t.Fatal("draft saved to wrong song", s.Show.Songs, p.View().Content)
	}
	sendHistoryKey(&p, tea.KeyRight)
	openPracticeWAV(t, &p, practiceWAV(t, 44100))
	hash := p.practice.track.Hash
	showKeys(&p, '-', 'q', 's')
	panelView(t, p, "Replace song WAV link?")
	showKeys(&p, 'n')
	if p.quitting || s.Show.Songs[1].Practice.Hash == hash {
		t.Fatal("relinked without approval")
	}
	showKeys(&p, 'q', 's', 'y')
	if !p.quitting || s.Show.Songs[1].Practice.Hash != hash {
		t.Fatal("link not replaced after approval", p.View().Content)
	}
}

func TestPracticeRigGuard(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, '-', tea.KeyEsc, 'i')
	if cmd := sendLibrary(&p, 'p'); cmd != nil || p.browser.switching {
		t.Fatal("started switch behind confirmation")
	}
	panelView(t, p, "Unsaved Practice", "Switch Rig?")
	showKeys(&p, tea.KeyEsc, tea.KeyEsc)
	sendHistoryKey(&p, 'p')
	panelView(t, p, "Practice *", "95%")
}

func TestPracticeCancelQueuedSwitch(t *testing.T) {
	p, _ := practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, '-', tea.KeyEsc, 'i', 'p')
	first := sendLibrary(&p, 'd')
	if first == nil {
		t.Fatal("did not start the first switch")
	}
	sendLibrary(&p, 'v')
	applyPackMessage(&p, first())
	panelView(t, p, "Unsaved Practice", "Switch Rig?")
	sendLibrary(&p, tea.KeyEsc)
	if p.browser.busy || p.browser.switching || p.browser.cancel != nil {
		t.Fatal("canceled confirmation left a phantom worker")
	}
	sendLibrary(&p, 'p')
	panelView(t, p, "Unsaved Practice", "Switch Rig?")
}

func TestPracticeSongAfterRigSaveAs(t *testing.T) {
	p, s := practiceScreen(t)
	entry, _ := s.ResolveRig(p.rigRef())
	if err := s.AssignRigSlot(0, entry); err != nil {
		t.Fatal(err)
	}
	showKeys(&p, tea.KeyF6, 's', 'c', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyEnter)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, '-', tea.KeyUp, tea.KeyEsc, tea.KeyF11, tea.KeyEnter, 's', 'a', 'N')
	save := sendLibrary(&p, tea.KeyEnter)
	if save == nil {
		t.Fatal(p.View().Content)
	}
	applyPackMessage(&p, save())
	panelView(t, p, "Unsaved Practice", "Switch Rig?")
	if s.Show.Songs[0].Rig == p.rigRef() {
		t.Fatal("expected a new Rig")
	}
	showKeys(&p, tea.KeyEsc, tea.KeyF6, tea.KeyTab, 'r')
	if !p.practiceUnsaved() {
		t.Fatal("renaming a song discarded its Practice draft")
	}
	showKeys(&p, 'y', tea.KeyEnter, tea.KeyEsc)
	sendHistoryKey(&p, 'p')
	panelView(t, p, "Practice *", "xy", "95%")
	sendLibrary(&p, 's')
	if v := s.Show.Songs[0].Practice; v == nil || v.Settings.Speed != 95 || p.practiceUnsaved() {
		t.Fatal("could not save to original song after Save As", p.View().Content)
	}
}

func TestPracticeDeleteSong(t *testing.T) {
	p, s := practiceScreen(t)
	showKeys(&p, tea.KeyF6, 's', 'c', tea.KeyEnter, tea.KeyTab, 'a', 'x', tea.KeyEnter, tea.KeyEnter)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, '-', tea.KeyEsc, tea.KeyF6, tea.KeyTab, tea.KeyDelete)
	panelView(t, p, "Unsaved Practice")
	showKeys(&p, 'd', tea.KeyEsc)
	if !p.practiceUnsaved() || s.SongIndex != 1 {
		t.Fatal("canceling song deletion lost draft")
	}
	showKeys(&p, tea.KeyDelete, 'd', 'y')
	if p.practice.track != nil || p.practiceUnsaved() || s.SongIndex != 0 {
		t.Fatal("deleted song leaked a draft", p.View().Content)
	}
}

func TestPracticeToneGuard(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := dirtyAmp(t)
	p.practice = &practicePanel{player: new(practice.Player)}
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	showKeys(&p, '-', tea.KeyEsc)
	p.chainChanged = true
	sendLibrary(&p, 'z')
	panelView(t, p, "Unsaved Practice", "Restart for Tone A/B?")
	sendLibrary(&p, tea.KeyEsc)
	if p.tone != nil || !p.practiceUnsaved() {
		t.Fatal("comparison started behind confirmation")
	}
	p.chooser = &chooser{}
	msg := p.beginCapture()
	applyPackMessage(&p, msg)
	panelView(t, p, "Unsaved Practice", "Load tone?")
	if p.amp.Next != nil || p.quitting {
		t.Fatal("tone changed behind confirmation")
	}
	sendLibrary(&p, 's')
	if p.amp.Next == nil || !p.quitting || p.practiceUnsaved() {
		t.Fatal("tone change not resumed after saving")
	}
}
