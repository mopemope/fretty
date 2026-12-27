package tui

import (
	"path/filepath"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestAmpToneKnobs(t *testing.T) {
	p := dirtyAmp(t)
	sendHistoryKey(&p, 'z')
	showKeys(&p, 'P', '=', '4', tea.KeyEnter, 'R', tea.KeyLeft)
	expected := dsp.AmpTone{Presence: 4, Resonance: -1}
	check := func(want dsp.AmpTone) {
		t.Helper()
		if got := p.controls.Settings().Blocks[0].AmpTone; got != want {
			t.Fatalf("got %+v want %+v\n%s", got, want, p.View().Content)
		}
	}
	check(expected)
	if !p.ampUnsaved() || p.applyNumber("-7", 0) == "" || p.applyNumber("7", 0) == "" {
		t.Fatal("missing change or accepted bad limit")
	}
	sendHistoryKey(&p, 'z')
	check(dsp.AmpTone{Presence: 4})
	sendHistoryKey(&p, 'y')
	showKeys(&p, 'a')
	check(expected)
	changes := strings.Join(p.saveChanges(), " ")
	if !strings.Contains(changes, "Presence") || !strings.Contains(changes, "Resonance") {
		t.Fatal(changes)
	}
	for _, file := range []string{"tone.json", "tone.toml"} {
		dir := p.amp.RigDir
		if err := library.SaveAs(dir, file, p.ampSnapshot()); err != nil {
			t.Fatal(err)
		}
		preset, err := config.LoadRig(filepath.Join(dir, file))
		if err != nil {
			t.Fatal(err)
		}
		m, err := preset.Rig.Prepare()
		if err != nil || m.Settings().Blocks[0].AmpTone != expected {
			t.Fatal(file, err)
		}
	}
	showKeys(&p, 'u', '0')
	check(expected)
	sendLibrary(&p, '0')
	check(dsp.AmpTone{Presence: 4})
}

func TestAmpToneTargets(t *testing.T) {
	r := dsp.Rig{}
	for _, role := range []string{"pedal", "amp_head", "power_amp"} {
		r.Blocks = append(r.Blocks, dsp.Block{ID: role, Kind: "nam", Role: role, File: "../nam/testdata/synthetic.nam", Mix: 1})
	}
	m, err := r.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "amps", config.Preset{Rig: &r})
	p.width, p.height = 80, 24
	showKeys(&p, 'P', tea.KeyLeft, 'P', tea.KeyRight, 'R', tea.KeyRight)
	panelView(t, p, "› R RESONANCE 3")
	for i, want := range []dsp.AmpTone{{}, {Presence: -1}, {Presence: 1, Resonance: 1}} {
		if got := m.Settings().Blocks[i].AmpTone; got != want {
			t.Fatal(i, got)
		}
	}
}

func TestAmpToneLayout(t *testing.T) {
	p := newDemo()
	p.width, p.height = 112, 28
	panelView(t, p, "P PRES", "R RES")
	for _, k := range []rune{'p', 'r'} {
		model, _ := p.Update(tea.KeyPressMsg{Code: k, Mod: tea.ModShift})
		p = model.(panel)
		for range 8 {
			sendLibrary(&p, tea.KeyRight)
		}
		if !toneKnob(p.knob) {
			t.Fatal(p.knob)
		}
		for _, p.width = range []int{38, 56, 80, 112, 140} {
			for _, p.height = range []int{10, 18, 28} {
				panelView(t, p, knobNames[p.knob-1], "+6 dB")
			}
		}
	}
	for w := 50; w < 122; w++ {
		for k := 1; k <= len(knobNames); k++ {
			p.knob = k
			for _, line := range p.knobStrip(w, w >= 54) {
				if ansi.StringWidth(line) != w || strings.Contains(line, "\n") {
					t.Fatal(w, k, ansi.Strip(line))
				}
			}
		}
	}
}
