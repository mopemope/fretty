package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestFXPresetManagement(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := dirtyAmp(t)
	showKeys(&p, tea.KeyF5, tea.KeySpace, 'f', 'n', 'x', tea.KeyEsc)
	panelView(t, p, "1  Empty", "n Save as")
	showKeys(&p, 'n')
	panelView(t, p, "SAVE AS")
	applyPackMessage(&p, tea.PasteMsg{Content: "夕焼け"})
	showKeys(&p, 'm', 'u', 'q', tea.KeyEnter)
	panelView(t, p, "夕焼けmuq", "Preset saved")
	showKeys(&p, 'n', 'x', tea.KeyEsc, 's', 'y', 'f')
	panelView(t, p, "夕焼けmuq")
	showKeys(&p, tea.KeyEsc, tea.KeyF5, 'f', 's', 'f', 'n', 'A', tea.KeyEnter)
	showKeys(&p, 'n', tea.KeyBackspace, tea.KeyEnter)
	if p.fxMenu.bank.Names[0].Compressor != "" || !p.hasPreset(p.fxMenu.bank.Slots[0]) {
		t.Fatal("clearing a name should preserve the preset")
	}
	showKeys(&p, 'n', 'B', tea.KeyEnter)
	p = dirtyAmp(t)
	showKeys(&p, tea.KeyF5, 'f', tea.KeyDelete)
	panelView(t, p, "夕焼けmuq", "Delete Digital Delay 1?", "y Confirm")
	before := p.ampState()
	showKeys(&p, tea.KeyEsc, 'y')
	panelView(t, p, "夕焼けmuq")
	showKeys(&p, tea.KeyDelete, 'y')
	panelView(t, p, "1  Empty", "Deleted")
	bank, err := library.LoadFXPresets()
	if err != nil || bank.Names[0] != (library.FXNames{Compressor: "B"}) ||
		bank.Slots[0].Delay != (dsp.Delay{}) || bank.Slots[0].Compressor == (dsp.Compressor{}) {
		t.Fatal(bank, err)
	}
	if !p.muted || p.ampState() != before {
		t.Fatal("bank edits changed the current sound")
	}
}

func TestFXPresetNamingInterrupted(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, 'f', 's', 'f', 'n')
	applyPackMessage(&p, tea.PasteMsg{Content: strings.Repeat("夏", 32)})
	panelView(t, p, "夏", "Esc Cancel")
	applyPackMessage(&p, tea.BlurMsg{})
	applyPackMessage(&p, tea.FocusMsg{})
	showKeys(&p, 'u', 'q')
	panelView(t, p, "Text entry interrupted")
	if !p.muted || p.fxMenu != nil || p.demoPresets.Names[0].Delay != "" {
		t.Fatal("interrupted rename")
	}
}

func TestFXPresetDiff(t *testing.T) {
	p := newDemo()
	p.width, p.height = 80, 24
	p.demoFX = dsp.FX{}.WithDefaults()
	p.demoFX.Delay.Sync = "1/16"
	p.demoFX.Delay.TimeMS = 400
	showKeys(&p, tea.KeyF5, 'f', 's')
	p.demoFX.Delay.TimeMS = 401
	p.demoFX.Compressor.Makeup = 5
	showKeys(&p, 'f')
	view := panelView(t, p, "CURRENT → SELECTED", "Manual time", "401 ms → 400 ms")
	if strings.Contains(view, "Makeup") {
		t.Fatal("diff included another effect")
	}
	p.width, p.height = 38, 10
	showKeys(&p, 'd')
	panelView(t, p, "Manual time", "401 ms → 400 ms", "Esc Back")
	showKeys(&p, tea.KeyEnter, 'f', 'd')
	panelView(t, p, "No changes")
}

func TestFactoryPresets(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	for i, presets := range factoryPresets {
		showKeys(&p, tea.KeyF5)
		for j, preset := range presets {
			if err := preset.fx.Validate(); err != nil || !p.hasPreset(preset.fx) || preset.name == "" {
				t.Fatal(i, j, preset, err)
			}
			before := p.ampState()
			showKeys(&p, 'f', tea.KeyRight, '1'+rune(j))
			panelView(t, p, "Factory", preset.name)
			for _, key := range []rune{'s', 'n', tea.KeyDelete} {
				showKeys(&p, key)
				panelView(t, p, "Read only")
			}
			showKeys(&p, 'd')
			panelView(t, p, "Current → Selected", "Enter Recall")
			showKeys(&p, tea.KeyEsc, tea.KeyEnter)
			want := before.edit.FX
			p.copyFX(&want, preset.fx)
			if !p.muted || p.demoPresets != nil || p.demoFX != want || p.fxMenu != nil {
				t.Fatal(preset.name, p.demoFX, want)
			}
			sendHistoryKey(&p, 'z')
			if p.ampState() != before {
				t.Fatal("undo", preset.name)
			}
		}
	}
	showKeys(&p, tea.KeyF5, 'f', tea.KeyLeft, '3', tea.KeyEnter, 'f', 's')
	if p.demoPresets.Slots[0].Delay.Sync != "1/8." {
		t.Fatal("saving a factory copy")
	}
}

func TestFXPresetStaleEdit(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p, other := dirtyAmp(t), dirtyAmp(t)
	showKeys(&p, tea.KeyF5, 'f', 'n', 'A', tea.KeyEnter, 'n')
	showKeys(&other, tea.KeyF5, 'f', 'n', 'B', tea.KeyEnter)
	showKeys(&p, 'x', tea.KeyEnter)
	panelView(t, p, "Presets changed")
	showKeys(&p, tea.KeyEsc, tea.KeyDelete, 'y')
	panelView(t, p, "Presets changed")
	showKeys(&p, tea.KeyEsc, 'f')
	if p.fxMenu.bank.Names[0].Delay != "AB" {
		t.Fatal("lost concurrent rename")
	}
}

func TestFXPresetFineDiff(t *testing.T) {
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, 'f', 's', tea.KeyDown, tea.KeyDown, tea.KeyDown, tea.KeyDown)
	showKeys(&p, '=', '2', '5', '.', '0', '4', tea.KeyEnter, 'f', 'd')
	if p.demoFX.Delay.Mix != .2504 {
		t.Fatal(p.demoFX.Delay.Mix)
	}
	panelView(t, p, "Mix", "25.04% → 25.00%")
	showKeys(&p, tea.KeyEnter)
	if p.demoFX.Delay.Mix != .25 {
		t.Fatal("recall did not apply the fine change")
	}
}

func TestFXSmallChanges(t *testing.T) {
	a := dsp.FX{}.WithDefaults()
	b := a
	b.Delay.Feedback = .3001
	b.Chorus.Mix = .3003
	b.Chorus.Rate = .8001
	var changes saveChanges
	changes.fx(a, b)
	if len(changes) != 3 {
		t.Fatal(changes)
	}
	for i, want := range []string{"30.00% → 30.01%", "0.8000 Hz → 0.8001 Hz", "30.00% → 30.03%"} {
		if !strings.Contains(changes[i], want) {
			t.Fatal(changes)
		}
	}
	changes = nil
	b = a
	b.Chorus.Rate -= .000001
	changes.fx(a, b)
	if len(changes) != 1 || !strings.Contains(changes[0], "Δ -1e-06 Hz") {
		t.Fatal(changes)
	}
}
