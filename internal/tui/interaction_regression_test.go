package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestRejectedSearchProtectsTransport(t *testing.T) {
	for _, key := range []rune{'k', 'f'} {
		for _, screen := range []string{"FX", "Rig", "Tuner", "Rhythm", "Practice", "Compare", "Board", "Library", "Help"} {
			t.Run(string(key)+screen, func(t *testing.T) {
				p := dirtyAmp(t)
				p.latest = ampPanel("").latest
				switch screen {
				case "FX":
					showKeys(&p, tea.KeyF5)
				case "Rig":
					p, _ = showPanel(t)
					showKeys(&p, tea.KeyRight, 'e')
				case "Tuner":
					showKeys(&p, 't')
				case "Rhythm":
					showKeys(&p, tea.KeyF10)
				case "Practice":
					p, _ = practiceScreen(t)
					openPracticeWAV(t, &p, practiceWAV(t, 48000))
				case "Compare":
					p = ampPanel("")
					p.amp = nil
					p.latest = nil
					p.comparison = &Comparison{Names: [2]string{"a", "b"}}
				case "Library":
					p, _ = showPanel(t)
					showKeys(&p, 'i')
				case "Help":
					showKeys(&p, '?')
				case "Board":
					showKeys(&p, 'B')
				}
				before := p.ampState()
				for _, word := range []string{"quad", "ultra"} {
					commandKey(&p, key)
					panelView(t, p, "Search unavailable", "Esc")
					for _, k := range word {
						showKeys(&p, k)
						if !p.controls.Muted() || p.quitting || p.confirm != nil || p.ampState() != before {
							t.Fatal("search reached controls", word)
						}
					}
					showKeys(&p, tea.KeyEnter, tea.KeyEsc)
					if p.inputNotice != "" || p.quitting {
						t.Fatal("failed dismissal")
					}
				}
			})
		}
	}
}

func TestLibraryApplyDirtyAmp(t *testing.T) {
	p, s := showPanel(t)
	s.EnableBackup()
	showKeys(&p, tea.KeyRight, 'i')
	apply := sendLibrary(&p, 'p')
	if apply == nil {
		t.Fatal("missing worker")
	}
	applyPackMessage(&p, apply())
	p = sessionPanel(s.Next, s)
	if !p.ampUnsaved() || p.browser.visible || p.input != 1 {
		t.Fatal("identical apply lost edits")
	}
	showKeys(&p, 'i')
	cmd := sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, cmd())
	if cmd := sendLibrary(&p, 'p'); cmd != nil || p.confirm == nil {
		t.Fatal("replacement skipped confirmation")
	}
	showKeys(&p, tea.KeyEsc)
	if p.input != 1 || !p.ampUnsaved() || !p.browser.visible {
		t.Fatal("cancel lost edits")
	}
	showKeys(&p, 'p', 's')
	panelView(t, p, "Save Rig As")
	showKeys(&p, tea.KeyEsc, 'p')
	cmd = sendLibrary(&p, 'd')
	if cmd == nil {
		t.Fatal("discard didn't resume")
	}
	applyPackMessage(&p, cmd())
	if s.Next == nil || s.Next.Preset.InputDB != 0 {
		t.Fatal("wrong preset")
	}
}

func TestCompactFXTransport(t *testing.T) {
	p := dirtyAmp(t)
	showKeys(&p, 'b', tea.KeyF5)
	for w := 38; w <= 45; w++ {
		p.width = w
		for _, k := range "12345" {
			showKeys(&p, k)
			for _, key := range "mu" {
				showKeys(&p, key)
				line := strings.Split(ansi.Strip(p.View().Content), "\n")[0]
				state := "Muted"
				if key == 'u' {
					state = "Live"
				}
				for _, s := range []string{state, "BYPASS", "Unsaved"} {
					if !strings.Contains(line, s) {
						t.Fatal(w, line)
					}
				}
			}
		}
	}
}

func TestPaletteIntent(t *testing.T) {
	for _, tc := range []struct {
		query, want       string
		page, field, knob int
	}{
		{"drive gain", "FX · Drive Gain", drivePage, 1, 0},
		{"amp gain", "Amp GAIN", 0, 0, gainKnob},
		{"delay feed", "Feedback", delayPage, 3, 0},
		{"shift+p", "PRESENCE", 0, 0, presenceKnob},
		{"shift+r", "RESONANCE", 0, 0, resonanceKnob},
		{"pedalboard", "Pedalboard", delayPage, 0, 0},
		{"n amp", "Amp model", 0, 0, 0},
		{"amp model", "Amp model", 0, 0, 0},
		{"tap", "Tap tempo", 0, 0, 0},
		{"gain ab", "Gain A/B", 0, 0, 0},
		{"alt+4", "Drive", 0, 0, 0},
	} {
		t.Run(tc.query, func(t *testing.T) {
			p := newDemo()
			p.width, p.height = 80, 24
			commandKey(&p, 'k')
			showKeys(&p, []rune(tc.query)...)
			items := p.commands()
			if len(items) == 0 || !strings.Contains(items[0].label, tc.want) {
				t.Fatal(items)
			}
			showKeys(&p, tea.KeyEnter)
			if p.page != tc.page || p.field != tc.field || p.knob != tc.knob || p.ampUnsaved() {
				t.Fatal(p.page, p.field, p.knob)
			}
			if strings.Contains(tc.query, "amp") && tc.query != "amp gain" && p.chooser == nil {
				t.Fatal("amp picker did not open")
			}
			if items[0].blocked != "" && p.palette == nil {
				t.Fatal("instruction executed")
			}
			if tc.query == "pedalboard" && p.fxView != fxPedalboard {
				t.Fatal("board not open")
			}
		})
	}
}

func TestAlternateLayoutAndModifierEvents(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	applyPackMessage(&p, tea.KeyPressMsg{Code: '-', Mod: tea.ModShift, Text: "="})
	if p.number == nil {
		t.Fatal("shifted equals ignored")
	}
	showKeys(&p, '-', '3', tea.KeyEnter, 'u')
	for _, ctrl := range []rune{tea.KeyLeftCtrl, tea.KeyRightCtrl} {
		sendLibrary(&p, ctrl)
		commandKey(&p, 'z')
		if ctrl == tea.KeyLeftCtrl && p.input != -3 {
			t.Fatal("skipped confirmation")
		}
	}
	if p.input != 0 {
		t.Fatal("modifier canceled confirmation")
	}
	showKeys(&p, 'm', '=', '4', tea.KeyEnter)
	commandKey(&p, 'z')
	showKeys(&p, 'u')
	commandKey(&p, 'y')
	if p.input != 0 {
		t.Fatal("skipped redo confirmation")
	}
	sendLibrary(&p, tea.KeyRightCtrl)
	commandKey(&p, 'y')
	if p.input != 4 {
		t.Fatal("redo confirmation canceled")
	}
}

func TestLocalHelpAndTab(t *testing.T) {
	p := dirtyAmp(t)
	p.latest = ampPanel("").latest
	showKeys(&p, tea.KeyF10, '?')
	panelView(t, p, "Rhythm Help", "Reset 120")
	showKeys(&p, 'u', tea.KeyEsc)
	if !p.muted || p.rhythm == nil || p.rhythm.help {
		t.Fatal("rhythm help leaked")
	}
	p, _ = practiceScreen(t)
	openPracticeWAV(t, &p, practiceWAV(t, 48000))
	panelView(t, p, "Tab More", "Esc Back")
	showKeys(&p, tea.KeyTab, '?')
	panelView(t, p, "Practice Help", "Shift+X", "Esc Back")
	showKeys(&p, 'u', tea.KeyEsc)
	panelView(t, p, "Tab Main", "Esc Back")
	if !p.muted {
		t.Fatal("practice help leaked")
	}
}

func TestContextHints(t *testing.T) {
	p := dirtyAmp(t)
	p.width, p.height = 80, 24
	panelView(t, p, "Ctrl+K Find")
	p.recorder = &testRecorder{}
	showKeys(&p, 'u', 'v')
	panelView(t, p, "F5 stops REC", "Alt+1–5 FX")
	p.width, p.height = 38, 10
	panelView(t, p, "F5 stops REC", "Alt+1–5 FX", "PRE", "POST", "v Stop")
	p.width, p.height = 80, 24
	showKeys(&p, '1')
	liveFXPress(&p, '1')
	panelView(t, p, "Esc → Alt+1–5")
	p = dirtyAmp(t)
	showKeys(&p, 'u', tea.KeyF5, '4', tea.KeyRight)
	panelView(t, p, "Drive  ON (2s)")
	showKeys(&p, tea.KeyRight, tea.KeyLeft)
	panelView(t, p, "Drive  OFF (2s)")
	p, _ = showPanel(t)
	showKeys(&p, 'i', '?', '7')
	panelView(t, p, "mutes unless rhythm plays")
}

func TestLibraryQueuedApplyProtectsAmp(t *testing.T) {
	p, _ := showPanel(t)
	showKeys(&p, tea.KeyRight, 'i')
	load := sendLibrary(&p, tea.KeyEnter)
	applyPackMessage(&p, load())
	preview := sendLibrary(&p, 'v')
	if preview == nil {
		t.Fatal("missing preview")
	}
	showKeys(&p, 'p')
	if cmd := applyPackMessage(&p, preview()); cmd != nil || p.confirm == nil || p.browser.busy {
		t.Fatal("queued apply bypassed edit confirmation")
	}
	showKeys(&p, tea.KeyEsc)
	if !p.ampUnsaved() || p.input != 1 {
		t.Fatal("lost amp edit")
	}
}

func TestLibrarySavedAmpCopy(t *testing.T) {
	p, _ := showPanel(t)
	showKeys(&p, tea.KeyRight, 'i', 's')
	applyPackMessage(&p, tea.PasteMsg{Content: "copy"})
	save := sendLibrary(&p, tea.KeyEnter)
	if save == nil {
		t.Fatal("missing save")
	}
	applyPackMessage(&p, save())
	showKeys(&p, tea.KeyEsc)
	if p.ampUnsaved() || p.input != 1 {
		t.Fatal("saved copy still dirty")
	}
}

func TestDriveBoardRangeAndCycle(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	for _, page := range []int{delayPage, compressorPage, chorusPage, drivePage, tremoloPage, delayPage} {
		showKeys(&p, tea.KeyF5)
		if p.page != page {
			t.Fatalf("page %d, want %d", p.page, page)
		}
	}
	applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeyF5, Mod: tea.ModShift})
	showKeys(&p, 'B')
	panelView(t, p, "3–5/5", "Enter Edit")
}

func TestRejectedSearchInDialogs(t *testing.T) {
	for _, key := range []rune{'f', 'k'} {
		for _, name := range []string{"Tone", "Takes", "Quit", "Chooser", "Gate", "Show"} {
			t.Run(string(key)+"/"+name, func(t *testing.T) {
				p := dirtyAmp(t)
				word := "quad"
				switch name {
				case "Tone":
					showKeys(&p, 'z')
					word = "ultra"
				case "Takes":
					p, _ = practiceScreen(t)
					p.recorder = new(takeSaver)
					openPracticeWAV(t, &p, practiceWAV(t, 48000))
					p.practice.settings.Loop = true
					arm := sendLibrary(&p, 'v')
					applyPackMessage(&p, arm())
					panelView(t, p, "u Start recording")
					word = "ultra"
				case "Quit":
					showKeys(&p, 'q')
				case "Chooser":
					showKeys(&p, 'o')
				case "Gate":
					p.gateLearn = p.controls.LearnGate()
				case "Show":
					p, _ = showPanel(t)
					showKeys(&p, tea.KeyRight, tea.KeyF6)
				}
				confirm := p.confirm
				commandKey(&p, key)
				showKeys(&p, []rune(word)...)
				if !p.controls.Muted() || p.quitting || p.confirm != confirm {
					t.Fatal("typing reached a dialog action")
				}
				panelView(t, p, "Search unavailable")
				showKeys(&p, tea.KeyEsc)
				if p.inputNotice != "" || p.confirm != confirm {
					t.Fatal("unexpected dismissal")
				}
			})
		}
	}
}

func TestSearchGuardRespectsTextAndMute(t *testing.T) {
	p := dirtyAmp(t)
	showKeys(&p, 'o', '/')
	if p.chooser == nil || p.chooser.editing != "Search" {
		t.Fatal("search not active")
	}
	commandKey(&p, 'k')
	showKeys(&p, 'u', 'q', 'd')
	if p.inputNotice != "" || p.chooser.text != "uqd" || p.quitting || !p.muted {
		t.Fatal("intercepted editable field")
	}
	showKeys(&p, tea.KeyEsc, tea.KeyEsc, 'z', 'u')
	if p.muted || p.tone == nil {
		t.Fatal("not comparing")
	}
	commandKey(&p, 'f')
	showKeys(&p, 'm')
	if !p.controls.Muted() || p.inputNotice == "" {
		t.Fatal("manual mute unavailable")
	}
	showKeys(&p, tea.KeyEsc)
	if p.tone == nil || !p.muted {
		t.Fatal("dismissal changed comparison")
	}
}
