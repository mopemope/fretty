package tui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/practice"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/tuner"
)

func TestWideAmpResizeAndAlerts(t *testing.T) {
	p := dirtyAmp(t)
	p.recorder = &testRecorder{}
	p.name = strings.Repeat("音🎸", 70)
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	for _, size := range [][2]int{{37, 10}, {38, 9}, {38, 10}, {73, 24}, {74, 24}, {80, 24}, {99, 28}, {100, 27}, {100, 28}, {120, 32}, {144, 40}, {38, 10}, {100, 28}} {
		w, h := size[0], size[1]
		applyPackMessage(&p, tea.WindowSizeMsg{Width: w, Height: h})
		if w < 38 || h < 10 {
			panelView(t, p, "Muted")
			continue
		}
		view := ansi.Strip(panelView(t, p, "PRE", "POST", "m Mute"))
		wide := w >= 100 && h >= 28
		if strings.Contains(view, "PRE before input gain") != wide {
			t.Fatal(w, h, view)
		}
		if !wide {
			continue
		}
		if p.contentWidth() != min(w-5, 115) {
			t.Fatal(w, p.contentWidth())
		}
		for _, take := range []recording.Status{{}, {Preparing: true}, {Active: true}, {Saving: true}, {Err: errors.New(strings.Repeat("失敗", 80))}} {
			p.take = take
			p.held.Output = 1.1
			view = ansi.Strip(panelView(t, p, "CLIP", "POST: lower output", "KEYS", "Unsaved", "PRE", "POST"))
			if take.Busy() && (strings.Contains(view, "s Save") || strings.Contains(view, "v Record")) {
				t.Fatal(view)
			}
			if take.Err != nil && !strings.Contains(view, "WAV error") {
				t.Fatal(view)
			}
			lines := strings.Split(view, "\n")
			if !strings.Contains(lines[len(lines)-6], "PRE ") || !strings.Contains(lines[len(lines)-4], "POST ") {
				t.Fatal(view)
			}
			for _, line := range lines {
				if ansi.StringWidth(line) >= w {
					t.Fatal(line)
				}
			}
		}
		p.take = recording.Status{}
		p.held.Output = 0
	}
	showKeys(&p, '1')
	panelView(t, p, "Enter Gate "+on(!p.knobs().enabled))
	showKeys(&p, '3')
	if strings.Contains(panelView(t, p, "←→ BASS"), "Enter Chain") {
		t.Fatal("inactive Enter")
	}
	showKeys(&p, tea.KeyEsc, tea.KeyEnter)
	panelView(t, p, "↑↓ Adjust", "Enter Replace", "Baseline")
	showKeys(&p, tea.KeyEsc, 'x')
	panelView(t, p, "←→ Adjust", "Enter Done", "Baseline")
	showKeys(&p, tea.KeyEsc, tea.KeyF5)
	panelView(t, p, "CURRENT", "BASELINE", "Delay")
	p.chainChanged = true
	if strings.Contains(panelView(t, p), "BASELINE") {
		t.Fatal("stale baseline")
	}
}

func TestContextualCommands(t *testing.T) {
	p := dirtyAmp(t)
	p.width, p.height = 100, 28
	p.latest = func() tuner.Reading { return tuner.Reading{} }
	p.practice = &practicePanel{player: new(practice.Player)}
	p.recorder = &testRecorder{}
	showKeys(&p, tea.KeyF12, 'b')
	panelView(t, p, "b Resume NAM", "F12 Amp")
	showKeys(&p, '?')
	panelView(t, p, "Help / Play", "b Resume NAM", "F12 Amp")
	showKeys(&p, tea.KeyEsc, 'b', tea.KeyEsc, '?', '/')
	for query, match := range map[string]string{"di": "Shift+V DI", "shift+v": "after unmute", "v record": "v Record", "EQ": "Bass", "bass": "3 Bass", "treble": "5 Treble", "gain ab": "gain A/B"} {
		p.helpSearch = &helpFilter{query: query}
		panelView(t, p, match)
	}
	showKeys(&p, tea.KeyEsc, tea.KeyEsc)
	for _, k := range []rune{tea.KeyEnter, 'x', tea.KeyF5} {
		showKeys(&p, k, '?')
		body := strings.Join(p.helpBody(75), "\n")
		if k == tea.KeyF5 && !strings.Contains(body, "Esc → F10 Rhythm") || k != tea.KeyF5 && !strings.Contains(body, "Esc → Ctrl+P Practice") {
			t.Fatal(body)
		}
		showKeys(&p, tea.KeyEsc, tea.KeyEsc)
	}
	p.width, p.height = 80, 16
	showKeys(&p, 'u', '?', tea.KeyRight)
	if p.helpTop == 0 || p.muted {
		t.Fatal(p.View().Content)
	}
	showKeys(&p, tea.KeyLeft)
	if p.helpTop != 0 {
		t.Fatal(p.helpTop)
	}
}

func TestSymbolShortcutsAndText(t *testing.T) {
	plus := tea.KeyPressMsg{Code: ';', Mod: tea.ModShift, Text: "+"}
	for _, key := range []tea.KeyPressMsg{plus, {Code: '=', Mod: tea.ModShift, Text: "+"}, {Code: '=', Mod: tea.ModShift}, {Code: '+', Text: "+"}} {
		p, _ := testLibrary(t)
		sendLibrary(&p, 'i')
		applyPackMessage(&p, key)
		if len(p.browser.draft.Preset.Rig.Blocks) != 2 {
			t.Fatal(key)
		}
		sendLibrary(&p, 'x')
		panelView(t, p, "Ctrl+Z Undo")
		sendHistoryKey(&p, 'z')
		if len(p.browser.draft.Preset.Rig.Blocks) != 2 {
			t.Fatal("undo")
		}
	}
	p, _ := testLibrary(t)
	showKeys(&p, 'i')
	for _, mod := range []tea.KeyMod{tea.ModCtrl, tea.ModAlt} {
		applyPackMessage(&p, tea.KeyPressMsg{Code: '=', Mod: mod, Text: "+"})
	}
	repeat := plus
	repeat.IsRepeat = true
	applyPackMessage(&p, repeat)
	if len(p.browser.draft.Preset.Rig.Blocks) != 1 {
		t.Fatal("unexpected add")
	}
	showKeys(&p, '/')
	applyPackMessage(&p, plus)
	applyPackMessage(&p, tea.PasteMsg{Content: ":?音"})
	if p.browser.text != "+:?音" || p.rigSlots != nil || p.menuOpen {
		t.Fatal(p.View().Content)
	}
	showKeys(&p, tea.KeyEsc, 'H')
	panelView(t, p, "Recent selections")
	showKeys(&p, tea.KeyEsc, ':')
	if p.rigSlots == nil {
		t.Fatal("library slots")
	}
	p = newDemo()
	p.width, p.height = 100, 28
	sendLibrary(&p, 'p')
	applyPackMessage(&p, plus)
	if !p.chooser.addPedal {
		t.Fatal("pedal")
	}
	p, _ = testLibrary(t)
	showKeys(&p, 'i', 'w', 'd', 'w', 'c', tea.KeyDown)
	applyPackMessage(&p, plus)
	if p.browser.mixer.mix.Left.DelaySamples != 48 {
		t.Fatal("mixer")
	}
	p, _ = packPanel(t, true)
	if cmd := applyPackMessage(&p, plus); cmd == nil || !p.browser.pack.add {
		t.Fatal("variants")
	}
	p, _ = practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 44100))
	applyPackMessage(&p, plus)
	if p.practice.settings.Speed != 105 {
		t.Fatal("speed")
	}
}

func TestGoToRoutesAndBusy(t *testing.T) {
	for _, id := range []int{menuFX, menuShow, menuRhythm, menuSlots, menuPlay, menuPractice} {
		p, _ := practiceScreen(t)
		p.latest = func() tuner.Reading { return tuner.Reading{} }
		p.width, p.height = 38, 10
		applyPackMessage(&p, tea.KeyPressMsg{Code: ';', Mod: tea.ModShift, Text: ":"})
		for range 15 {
			if p.menuIndex == id {
				break
			}
			sendLibrary(&p, tea.KeyDown)
		}
		if p.menuIndex != id {
			t.Fatal(id, p.View().Content)
		}
		applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyEnter, IsRepeat: true})
		if !p.menuOpen {
			t.Fatal("repeat")
		}
		p.recorder = &testRecorder{event: recording.Status{Generation: 1, Active: true}}
		applyPackMessage(&p, meterTick{})
		panelView(t, p, "F5 FX stops REC", "v Stop")
		if id == menuShow || id == menuSlots || id == menuPractice {
			panelView(t, p, "wait for save", "Unavailable")
			sendLibrary(&p, tea.KeyEnter)
			if !p.menuOpen || !p.take.Active {
				t.Fatal("recording interrupted")
			}
			sendLibrary(&p, 'v')
			panelView(t, p, "Saving", "Unavailable")
			p.recorder.(*testRecorder).event = recording.Status{Generation: 2}
			applyPackMessage(&p, meterTick{})
		}
		sendLibrary(&p, tea.KeyEnter)
		ok := map[int]bool{menuFX: p.page == delayPage && p.take.Saving, menuRhythm: p.rhythm != nil, menuShow: p.show != nil, menuSlots: p.rigSlots != nil, menuPractice: p.practicing(), menuPlay: p.playingView()}
		if p.menuOpen || !ok[id] {
			t.Fatal(id, p.View().Content)
		}
	}
}

func TestWidePlayShowAndStageRoutes(t *testing.T) {
	p, s := showPanel(t)
	p.width, p.height = 100, 28
	showKeys(&p, tea.KeyF6, 's', 'A', tea.KeyEnter, tea.KeyTab, 'a', '1', tea.KeyEnter, 'a', '2', tea.KeyEnter, tea.KeyEsc, tea.KeyF12)
	s.SongIndex = 1
	panelView(t, p, "F7 A", "Ctrl+→ Next  2", "F12 Amp")
	showKeys(&p, tea.KeyF12)
	p.rig.Blocks[0].Branch = "L"
	if p.shortRoute(75) != "" {
		t.Fatal("parallel route drawn as serial")
	}
	if strings.Contains(ansi.Strip(panelView(t, p)), "──▶") {
		t.Fatal("serial cards for parallel route")
	}

	p = newDemo()
	p.width, p.height = 120, 32
	showKeys(&p, 'p', '+', tea.KeyDown, tea.KeyEnter, '6')
	panelView(t, p, "Gold Drive", "Silk Comp")
	showKeys(&p, tea.KeyEnter)
	panelView(t, p, "6 Pedal 1/2")
}

func TestGoToStaleChoiceAndTextIsolation(t *testing.T) {
	p := ampPanel("")
	p.width, p.height = 100, 28
	sendLibrary(&p, ':')
	p.menuIndex = menuRhythm
	p.latest = nil
	sendLibrary(&p, tea.KeyEnter)
	if !p.menuOpen || p.rhythm != nil || p.playingView() {
		t.Fatal("stale destination executed")
	}
	showKeys(&p, tea.KeyEsc, '?', '/')
	applyPackMessage(&p, tea.KeyPressMsg{Code: ';', Text: ":", Mod: tea.ModShift})
	applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyExtended, Text: "音色"})
	if !p.help || p.menuOpen || p.helpSearch.query != ":音色" {
		t.Fatal(p.View().Content)
	}
	applyPackMessage(&p, tea.BlurMsg{})
	if p.help || p.helpSearch != nil || p.menuOpen || !p.muted {
		t.Fatal("focus loss")
	}
}

func TestCompareHelpAfterReveal(t *testing.T) {
	p := ampPanel("")
	p.width, p.height = 100, 28
	p.comparison = &Comparison{Blind: true, Loudness: true}
	sendLibrary(&p, '?')
	panelView(t, p, "f Prefer", "Enter Reveal", "Esc Quit")
	showKeys(&p, tea.KeyEsc, tea.KeyEnter, '?')
	view := panelView(t, p, "Help / Compare", "Esc Quit")
	if strings.Contains(view, "f Prefer") || strings.Contains(view, "Enter Reveal") {
		t.Fatal(view)
	}
}
