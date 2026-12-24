package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/library"
)

func preferenceAmp(t *testing.T) panel {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, name := range []string{"FRETTY_THEME", "FRETTY_DENSITY", "NO_COLOR"} {
		t.Setenv(name, "")
	}
	p := dirtyAmp(t)
	p.display = displayDefaults()
	return p
}

func TestSettingsBindings(t *testing.T) {
	p := preferenceAmp(t)
	p.hasEffects = true
	commandKey(&p, 'g')
	panelView(t, p, "SETTINGS", "Theme", "s Save")
	showKeys(&p, tea.KeyEnd, tea.KeyUp, tea.KeyUp, tea.KeyEnter, 'u')
	panelView(t, p, "Reserved key")
	showKeys(&p, 'o')
	panelView(t, p, "Used by Tones")
	showKeys(&p, 'h', 's')
	if !p.muted || p.settings != nil || displayDefaults().bound("b") != "h" {
		t.Fatal(p.View().Content)
	}
	before := p.controls.Bypassed()
	showKeys(&p, 'b')
	if p.controls.Bypassed() != before {
		t.Fatal("old binding active")
	}
	showKeys(&p, 'h')
	if p.controls.Bypassed() == before {
		t.Fatal("new binding inactive")
	}
	commandKey(&p, 'k')
	showKeys(&p, []rune("bypass")...)
	panelView(t, p, "Bypass · h")
	showKeys(&p, tea.KeyEnter)
	if p.controls.Bypassed() != before {
		t.Fatal("palette ignored binding")
	}
	commandKey(&p, 'k')
	showKeys(&p, []rune("settings")...)
	showKeys(&p, tea.KeyEnter, '0', tea.KeyEsc)
	if p.display.bound("b") != "h" {
		t.Fatal("cancel applied")
	}
	commandKey(&p, 'g')
	showKeys(&p, '0', 's')
	if displayDefaults().bound("b") != "b" {
		t.Fatal("reset failed")
	}
}

func TestSettingsDisplay(t *testing.T) {
	p := preferenceAmp(t)
	p.width, p.height = 150, 36
	if rows := strings.Join(p.wideKeys(38, 34), " "); !strings.Contains(rows, "SOUND") || !strings.Contains(rows, "CHANGES") {
		t.Fatal(rows)
	}
	commandKey(&p, 'g')
	for i := 0; i < 5; i++ {
		showKeys(&p, tea.KeyRight, tea.KeyDown)
	}
	showKeys(&p, 's')
	if rows := strings.Join(p.wideKeys(38, 34), " "); strings.Contains(rows, "SOUND") || strings.Contains(rows, "CHANGES") || !strings.Contains(rows, "Ctrl+G") {
		t.Fatal(rows)
	}
	d := displayDefaults()
	if d.theme != 1 || d.density != 1 || !d.simple || !d.hideKeys || !d.hideChanges {
		t.Fatal(d)
	}
	if row := p.meterRow("PRE", .5, 1, 80); !strings.Contains(row, "CLIP") || strings.Contains(row, "-6.0") {
		t.Fatal(row)
	}
	t.Setenv("NO_COLOR", "1")
	if displayDefaults().theme != 2 {
		t.Fatal("NO_COLOR")
	}
	commandKey(&p, 'g')
	showKeys(&p, tea.KeyEnd, tea.KeyEnter)
	applyPackMessage(&p, tea.BlurMsg{})
	if p.settings != nil || p.inputNotice == "" {
		t.Fatal("capture not interrupted")
	}
}

func TestInvalidDisplaySettings(t *testing.T) {
	p := preferenceAmp(t)
	v := displayPreferences{Theme: "default", Density: "auto", Keys: "omncbjx"}
	if err := library.DisplaySettings.Save(v); err != nil {
		t.Fatal(err)
	}
	p.display = displayDefaults()
	commandKey(&p, 'g')
	showKeys(&p, '0', 's')
	panelView(t, p, "read only")
	var after displayPreferences
	if err := library.DisplaySettings.Load(&after); err != nil || after != v {
		t.Fatal(err, after)
	}
}

func TestSettingsScope(t *testing.T) {
	p := preferenceAmp(t)
	p.display.keys = "fhly;op"
	for _, k := range remappable {
		if p.display.resolve(p.display.bound(string(k))) != string(k) {
			t.Fatal(k)
		}
	}
	help := strings.Join(p.helpBody(80), " ")
	if !strings.Contains(help, "f Tones") || strings.Contains(help, "o Tones") {
		t.Fatal(help)
	}
	showKeys(&p, 'u')
	commandKey(&p, 'g')
	showKeys(&p, tea.KeyEnd, tea.KeyEnter)
	if p.settings == nil || p.settings.capture || p.muted {
		t.Fatal(p.View().Content)
	}
	showKeys(&p, 'm', tea.KeyEnter, 'q')
	if !p.muted || !p.settings.capture || p.quitting {
		t.Fatal(p.View().Content)
	}
	showKeys(&p, tea.KeyEsc, tea.KeyEsc, 'f')
	if p.chooser == nil {
		t.Fatal("remapped Tones unavailable")
	}
}
