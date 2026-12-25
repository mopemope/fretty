package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
)

func TestFXCompare(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, p := range []panel{newDemo(), dirtyAmp(t)} {
		p.width, p.height = 38, 10
		showKeys(&p, tea.KeyF5, 'f', tea.KeyRight, '2', tea.KeyEnter)
		panelView(t, p, "FX [A] B", "Rock Solo")
		p.markAmpClean()
		gains := p.savedGainMemory()
		showKeys(&p, 'a')
		if p.ampUnsaved() || p.stageSettings().FX.Delay.TimeMS != 380 {
			t.Fatal("first switch did not clone the active side")
		}
		showKeys(&p, tea.KeyDown, tea.KeyDown, tea.KeyRight)
		panelView(t, p, "FX A [B]", "Rock Solo *", "381 ms")
		b := p.ampState()
		showKeys(&p, 'a')
		if strings.Contains(panelView(t, p, "FX [A] B", "380 ms"), "Rock Solo *") || p.ampUnsaved() {
			t.Fatal("A was not clean")
		}
		a := p.ampState()
		applyPackMessage(&p, tea.KeyPressMsg{Code: 'a', IsRepeat: true})
		if p.ampState() != a {
			t.Fatal("held key swapped sides")
		}
		sendHistoryKey(&p, 'z')
		if p.ampState() != b {
			t.Fatal("undo lost B")
		}
		sendHistoryKey(&p, 'y')
		if p.ampState() != a {
			t.Fatal("redo lost A")
		}
		showKeys(&p, 'a', 'f', tea.KeyRight, '1', tea.KeyEnter)
		panelView(t, p, "Slapback", "FX A [B]")
		showKeys(&p, tea.KeyF5, tea.KeySpace, 'a', tea.KeySpace, tea.KeyF5, tea.KeySpace, tea.KeyF5, 'a')
		panelView(t, p, "FX [A] B", "Rock Solo")
		f := p.stageSettings().FX
		if f.Delay.TimeMS != 380 || !f.Chorus.Enabled || f.Compressor.Enabled || !p.pairs[1].b || p.savedGainMemory() != gains || !p.muted {
			t.Fatal("cross-effect or gain leak", f)
		}
		showKeys(&p, 'x')
		panelView(t, p, "Copied FX A → B")
		sendHistoryKey(&p, 'z')
		showKeys(&p, 'a')
		panelView(t, p, "Slapback")
		showKeys(&p, 'x', 'a')
		panelView(t, p, "FX [A] B", "Slapback")
		if p.stageSettings().FX.Delay.TimeMS != 90 {
			t.Fatal("copy changed the wrong side")
		}
	}
}

func TestFXCompareLiveGain(t *testing.T) {
	p := dirtyAmp(t)
	showKeys(&p, tea.KeyF5, tea.KeyF5, tea.KeySpace, 'a', tea.KeyUp, tea.KeyRight, tea.KeyRight, 'a', 'u')
	before := p.ampState()
	showKeys(&p, 'a')
	panelView(t, p, "a again to raise gain", "GAIN REDUCTION")
	applyPackMessage(&p, tea.KeyPressMsg{Code: 'a', IsRepeat: true})
	p.edits.until = time.Time{}
	showKeys(&p, 'a', tea.KeyDown, 'a')
	if p.ampState() != before || p.muted {
		t.Fatal("raised gain without confirmation")
	}
	showKeys(&p, 'a')
	if p.controls.Settings().FX.Compressor.Makeup != 2 || p.muted {
		t.Fatal("confirmed change failed")
	}
	showKeys(&p, 'a', 'a')
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	if !p.muted || p.edits.pending != "" || p.ampState() != before {
		t.Fatal("confirmation survived blur")
	}
	showKeys(&p, 'a')
	if !p.muted || p.controls.Settings().FX.Compressor.Makeup != 2 {
		t.Fatal("muted switch")
	}
}

func TestFXCompareFailureAndLoad(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	showKeys(&p, tea.KeyF5, 'a', tea.KeySpace)
	p.pairs[0].other.Delay.TimeMS = 2000
	before, n := p.ampState(), len(p.edits.undo)
	showKeys(&p, 'a')
	if p.ampState() != before || len(p.edits.undo) != n {
		t.Fatal("failed switch changed state")
	}
	panelView(t, p, "Invalid FX")
	showKeys(&p, tea.KeyEsc, 'o', tea.KeyEnter)
	panelView(t, p, "Unsaved changes")
	showKeys(&p, 'd')
	if p.pairs != (fxPairs{}) {
		t.Fatal("new sound inherited comparison")
	}
}

func TestFXPresetUndo(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, p := range []panel{newDemo(), dirtyAmp(t)} {
		p.width, p.height = 38, 10
		showKeys(&p, tea.KeyF5, tea.KeySpace, 'f', '3', 'n', 'D', tea.KeyEnter, tea.KeyEnter)
		showKeys(&p, tea.KeyF5, 'f', '3', 'n', 'C', tea.KeyEnter, tea.KeyEsc, tea.KeyF5, tea.KeyF5)
		original := *p.fxBank
		showKeys(&p, tea.KeySpace)
		panelView(t, p, "D *")
		showKeys(&p, 'f', '3', 's', 'y')
		panelView(t, p, "f then Ctrl+Z")
		if strings.Contains(p.View().Content, "D *") {
			t.Fatal("overwrite did not clear marker")
		}
		replaced := *p.fxBank
		before, n := p.ampState(), len(p.edits.undo)
		showKeys(&p, 'f', '3', tea.KeyDelete, 'y')
		panelView(t, p, "Ctrl+Z Undo 3", "Deleted")
		showKeys(&p, tea.KeyRight)
		sendHistoryKey(&p, 'z')
		panelView(t, p, "Read only")
		showKeys(&p, tea.KeyLeft, '6')
		sendHistoryKey(&p, 'z')
		if *p.fxBank != replaced || p.fxMenu.row != 2 {
			t.Fatal("delete undo lost slot")
		}
		applyPackMessage(&p, tea.KeyPressMsg{Code: 'z', Mod: tea.ModCtrl, IsRepeat: true})
		if *p.fxBank != replaced {
			t.Fatal("held undo repeated")
		}
		sendHistoryKey(&p, 'z')
		if *p.fxBank != original || !p.muted || p.ampState() != before || len(p.edits.undo) != n {
			t.Fatal("overwrite undo lost state")
		}
		if p.demoTick == nil {
			if got, err := library.LoadFXPresets(); err != nil || got != original {
				t.Fatal("restore not persisted", err)
			}
		}
		showKeys(&p, tea.KeyEsc)
		panelView(t, p, "D *")
		sendHistoryKey(&p, 'z')
		if !p.stageSettings().FX.Delay.Enabled || strings.Contains(panelView(t, p, "FX [A] B"), "D *") {
			t.Fatal("normal undo or marker")
		}
	}
}

func TestFXPresetUndoConcurrent(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := dirtyAmp(t)
	showKeys(&p, tea.KeyF5, 'f', 's', 'f', tea.KeyDelete, 'y')
	q := dirtyAmp(t)
	showKeys(&q, tea.KeyF5, 'f', 'n', 'B', tea.KeyEnter)
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Presets changed")
	showKeys(&p, tea.KeyEsc, 'f')
	sendHistoryKey(&p, 'z')
	panelView(t, p, "Slot changed")
	got, err := library.LoadFXPresets()
	if err != nil || got != *q.fxBank || got.Names[0].Delay != "B" {
		t.Fatal("restored over another session", err)
	}
}

func TestFXCompareWidths(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, 'f', 'n')
	applyPackMessage(&p, tea.PasteMsg{Content: strings.Repeat("夕", 32)})
	showKeys(&p, tea.KeyEnter, tea.KeyEnter, tea.KeySpace)
	for _, size := range [][2]int{{38, 10}, {60, 16}, {80, 24}, {120, 32}} {
		p.width, p.height = size[0], size[1]
		view := ansi.Strip(panelView(t, p, "FX [A] B", "夕", "PRE", "POST"))
		if !strings.Contains(view, "… *") && !strings.Contains(view, "夕 *") {
			t.Fatal(view)
		}
	}
}

func TestFXPresetUndoScopeAndLimit(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, 'f', 's')
	for range maxPresetUndos + 2 {
		showKeys(&p, tea.KeySpace, 'f', 's', 'y')
	}
	if len(p.presetUndo[0]) != maxPresetUndos {
		t.Fatal("preset history limit")
	}
	showKeys(&p, tea.KeyF5, 'f')
	sendHistoryKey(&p, 'z')
	panelView(t, p, "No overwrite or delete")
	showKeys(&p, tea.KeyEsc, tea.KeyF5, tea.KeyF5, 'f', '2', 's', 'f', '2', tea.KeyDelete, 'y')
	// Reusing slot 2 must not restore the deleted preset over its replacement.
	showKeys(&p, 'n', 'R', tea.KeyEnter)
	sendHistoryKey(&p, 'z')
	if p.fxBank.Names[1].Delay != "R" || !p.fxBank.Slots[0].Delay.Enabled || p.fxMenu.row != 0 {
		t.Fatal("restored the wrong slot")
	}
	showKeys(&p, 'n', 'X', tea.KeyEnter)
	sendHistoryKey(&p, 'z')
	panelView(t, p, "No overwrite or delete")
}
