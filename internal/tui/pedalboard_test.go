package tui

import (
	"github.com/mopemope/fretty/internal/library"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func TestFXPedalboard(t *testing.T) {
	for _, size := range [][2]int{{38, 10}, {60, 12}, {80, 24}, {120, 32}} {
		p := newDemo()
		p.width, p.height = size[0], size[1]
		before := p.ampState()
		applyPackMessage(&p, tea.KeyPressMsg{Code: 'b', Mod: tea.ModShift})
		panelView(t, p, "Pedalboard", "PRE", "POST", "Space", "Enter Edit", "Muted")
		showKeys(&p, '?')
		if strings.Contains(panelView(t, p, "Select pedal", "Enter Edit"), "←→ Change") {
			t.Fatal("wrong help")
		}
		showKeys(&p, tea.KeyEsc)
		showKeys(&p, '2', tea.KeySpace, '3', tea.KeySpace, tea.KeyLeft, '=', tea.KeyHome)
		applyPackMessage(&p, tea.KeyPressMsg{Code: tea.KeySpace, IsRepeat: true})
		if p.fxView != fxPedalboard || p.page != compressorPage || p.number != nil || !p.demoFX.Chorus.Enabled || !p.demoFX.Compressor.Enabled || p.demoFX.Delay.Enabled {
			t.Fatal("wrong pedal or field")
		}
		panelView(t, p, "ON", "OFF")
		showKeys(&p, tea.KeyEnter, tea.KeyDown, 'B', '1', '2', tea.KeyEnter)
		if p.fxView != fxNormal || p.field != 1 {
			t.Fatal("lost focus")
		}
		showKeys(&p, 'B', tea.KeyEsc)
		sendHistoryKey(&p, 'z')
		sendHistoryKey(&p, 'z')
		if p.page != 0 || before != p.ampState() {
			t.Fatal("undo")
		}
	}
}

func TestFXPedalboardGuard(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	p.demoFX.Compressor = p.demoFX.WithDefaults().Compressor
	p.demoFX.Compressor.Makeup = 6
	p.take.Active = true
	showKeys(&p, 'B')
	if p.page != 0 {
		t.Fatal("interrupted take")
	}
	p.take.Active = false
	showKeys(&p, 'u', 'B', '2', tea.KeySpace)
	panelView(t, p, "Space again to raise gain")
	if p.demoFX.Compressor.Enabled {
		t.Fatal("boosted")
	}
	showKeys(&p, tea.KeySpace)
	if !p.demoFX.Compressor.Enabled {
		t.Fatal("confirmation failed")
	}
}

func TestFXPreview(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, p := range []panel{newDemo(), dirtyAmp(t)} {
		p.width, p.height = 38, 10
		showKeys(&p, 'B', '3', tea.KeySpace, '1', 'f', 'p')
		panelView(t, p, "Empty slot")
		before := p.ampState()
		n := len(p.edits.undo)
		showKeys(&p, tea.KeyRight, 'p')
		panelView(t, p, "FX Preview", "Slapback", "Muted", "PRE", "POST", "Esc Revert")
		if !p.muted || p.stageSettings().FX.Delay.TimeMS != 90 || !p.stageSettings().FX.Chorus.Enabled {
			t.Fatal("preview")
		}
		applyPackMessage(&p, tea.KeyPressMsg{Code: 'u', IsRepeat: true})
		if !p.muted {
			t.Fatal("repeat unmuted")
		}
		showKeys(&p, 'u', 's', 't', 'b', '2')
		if p.muted || p.controls.Muted() || p.page != delayPage || p.controls.Bypassed() {
			t.Fatal("preview keys leaked")
		}
		showKeys(&p, 'a')
		panelView(t, p, "Original", "Muted")
		if !p.controls.Muted() || p.ampState() != before {
			t.Fatal("original")
		}
		showKeys(&p, 'a', 'u', tea.KeyEsc)
		if !p.muted || p.fxMenu == nil || p.ampState() != before || len(p.edits.undo) != n {
			t.Fatal("cancel changed history")
		}
		showKeys(&p, tea.KeyDown, 'p', 'u', tea.KeyEnter)
		if !p.muted || p.fxMenu != nil || len(p.edits.undo) != n+1 || p.stageSettings().FX.Delay.TimeMS != 380 || !p.pairs[0].source.factory {
			t.Fatal("keep")
		}
		sendHistoryKey(&p, 'z')
		if p.ampState() != before {
			t.Fatal("undo")
		}
	}
}

func TestFXPreviewInterrupt(t *testing.T) {
	for _, event := range []tea.Msg{tea.BlurMsg{}, tea.WindowSizeMsg{Width: 37, Height: 10}} {
		p := newDemo()
		p.width, p.height = 80, 24
		showKeys(&p, tea.KeyF5, tea.KeySpace, 'f', 's', tea.KeySpace)
		before := p.ampState()
		showKeys(&p, 'f', 'p', 'u')
		if !p.demoFX.Delay.Enabled || p.muted {
			t.Fatal("user slot did not preview")
		}
		applyPackMessage(&p, event)
		if p.fxMenu != nil || !p.controls.Muted() || p.ampState() != before {
			t.Fatal("lost original")
		}
	}
}

func TestFXPreviewGuards(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := dirtyAmp(t)
	showKeys(&p, 'b', tea.KeyF5, 'f', tea.KeyRight, 'p')
	panelView(t, p, "Turn off bypass")
	showKeys(&p, tea.KeyEsc, 'b', 'f', tea.KeyRight)
	p.browser = &browser{session: &library.Session{Show: library.Show{Bindings: []library.Binding{{CC: 44, Action: "Delay"}}}}}
	p.ccAccepted[44] = true
	showKeys(&p, 'p')
	if p.fxMenu == nil || p.fxMenu.preview != nil || p.fxMenu.hint != "Release MIDI pedal first" {
		t.Fatal("accepted held pedal")
	}
}
