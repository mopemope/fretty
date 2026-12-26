package tui

import (
	"errors"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/recording"
)

func TestCommandHelpSearch(t *testing.T) {
	for _, tc := range []struct{ query, want string }{
		{"pedal", "h Pedal"}, {"cab", "y Cab IR"}, {"preset", "F5 → f Presets"},
		{"help", "? Help"}, {"F5", "F5 FX"}, {"delay feed", "Digital Delay Feedback"},
		{"chn", "Chain"}, {"revert", "Undo"},
	} {
		t.Run(tc.query, func(t *testing.T) {
			p := newDemo()
			p.width, p.height = 80, 24
			p.display.keys = "ohnybjx"
			showKeys(&p, '?', '/')
			applyPackMessage(&p, tea.PasteMsg{Content: tc.query})
			panelView(t, p, tc.want)
			showKeys(&p, tea.KeyEsc, tea.KeyEsc)
			commandKey(&p, 'k')
			applyPackMessage(&p, tea.PasteMsg{Content: tc.query})
			panelView(t, p, tc.want)
			sendLibrary(&p, tea.KeyEnter)
			ok := false
			switch tc.query {
			case "pedal":
				ok = p.chooser != nil && p.chooser.stage == pedalStage
			case "cab":
				ok = p.chooser != nil && p.chooser.cab
			case "preset":
				ok = p.fxMenu != nil && p.page == delayPage
			case "help":
				ok = p.help && p.helpSearch == nil
			case "F5":
				ok = p.page == delayPage && p.fxMenu == nil
			case "delay feed":
				ok = p.page == delayPage && p.field == 3
			case "chn":
				ok = p.stageMix.chain
			case "revert":
				if p.palette == nil || len(p.edits.undo) != 0 {
					t.Fatal("unavailable Undo was executed")
				}
				return
			}
			if !ok || !p.muted || p.palette != nil {
				t.Fatal(p.View().Content)
			}
		})
	}
}

func TestCommandHelpRecording(t *testing.T) {
	p := dirtyAmp(t)
	p.recorder = &testRecorder{}
	showKeys(&p, 'u', 'v', '?')
	if !strings.Contains(strings.Join(p.helpBody(80), "\n"), "F5 → f Presets stops REC") {
		t.Fatal(p.helpBody(80))
	}
	showKeys(&p, tea.KeyEsc)
	commandKey(&p, 'k')
	panelView(t, p, "stops REC")
	if p.muted || !p.take.Preparing {
		t.Fatal("opening command search interrupted recording")
	}
}

func TestDiagnosticGapSearch(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		p := ampPanel("")
		marks := 0
		if enabled {
			p.markGap = func() { marks++ }
			p.amp.Disabled = "--diagnostics"
			for _, size := range [][2]int{{38, 10}, {112, 28}} {
				p.width, p.height = size[0], size[1]
				if v := panelView(t, p, "Tones locked · Diagnostics"); strings.Contains(v, "o Tones") || strings.Contains(v, "model_dir") {
					t.Fatal(v)
				}
			}
			commandKey(&p, 'k')
			applyPackMessage(&p, tea.PasteMsg{Content: "tones"})
			panelView(t, p, "Tones locked", "Restart fretty tui")
			sendLibrary(&p, tea.KeyEnter)
			if p.palette == nil || p.chooser != nil {
				t.Fatal("disabled Tones was opened")
			}
			sendLibrary(&p, tea.KeyEsc)
		}
		showKeys(&p, '?', '/')
		for _, query := range []string{"gap", "mark", "dropout"} {
			p.helpSearch.query = query
			if v := panelView(t, p); strings.Contains(v, gapShortcut) != enabled {
				t.Fatal(query, v)
			}
		}
		showKeys(&p, tea.KeyEsc, tea.KeyEsc)
		commandKey(&p, 'k')
		applyPackMessage(&p, tea.PasteMsg{Content: "dropout"})
		if v := panelView(t, p); strings.Contains(v, gapShortcut) != enabled {
			t.Fatal(v)
		}
		sendLibrary(&p, tea.KeyEnter)
		if enabled && (marks != 1 || p.palette != nil) {
			t.Fatal("mark command did not use the diagnostic hook")
		}
	}
}

func TestDiagnosticGapInRhythm(t *testing.T) {
	p := ampPanel("")
	marks := 0
	p.markGap = func() { marks++ }
	p.recorder = &testRecorder{event: recording.Status{Err: errors.New("disk full")}}
	p.refreshRecording()
	p.held.Input = 1
	showKeys(&p, 'u', tea.KeyF10)
	p.failureNotice("Load failed")
	commandKey(&p, 'o')
	panelView(t, p, "RHYTHM", "Gap marked", "Live", "b 4/4", "CLIP PRE", "WAV error", "Esc Back")
	if marks != 1 || p.muted || p.rhythm == nil || !p.noticeError() || p.saveNotice != "Load failed" {
		t.Fatal(marks, p.View().Content)
	}
	sendLibrary(&p, 'm')
	commandKey(&p, 'o')
	panelView(t, p, "Gap marked", "Muted", "b 4/4", "Esc Back")
	p.gapDeadline = time.Now().Add(-time.Second)
	applyPackMessage(&p, meterTick{})
	if strings.Contains(p.View().Content, "Gap marked") || !p.noticeError() {
		t.Fatal("marker did not expire separately from the error")
	}
}
