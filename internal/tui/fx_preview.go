package tui

import (
	"fmt"
	"github.com/charmbracelet/x/ansi"
)

// Keep the preset menu modal while previewing. A release that was accepted
// before opening it can still change the sound, so wait for held pedals.
func (p *panel) beginFXPreview() {
	m := p.fxMenu
	if p.controls.Bypassed() {
		m.hint = "Turn off bypass to preview"
		return
	}
	if p.browser != nil {
		for _, b := range p.browser.session.Show.Bindings {
			if !b.Toggle && heldControl(b.Action) && p.ccAccepted[b.CC] {
				m.hint = "Release MIDI pedal first"
				return
			}
		}
	}
	before := p.ampState()
	m.preview = &before
	if !p.selectPreview(false) {
		m.preview = nil
	}
}

func (p *panel) selectPreview(original bool) bool {
	m := p.fxMenu
	if !p.muted {
		p.mute(true)
	}
	v := m.preview.edit
	if !original {
		p.copyFX(&v.FX, p.presetAt(m.row).fx)
	}
	if !p.publishFX(v) {
		m.hint = "FX change failed · muted"
		return false
	}
	m.hint = ""
	m.original = original
	return true
}

func (p *panel) closeFXMenu() {
	if m := p.fxMenu; m != nil && m.preview != nil {
		if !p.selectPreview(true) {
			return
		}
	}
	p.fxMenu = nil
}

func (p *panel) previewKey(key string) {
	m := p.fxMenu
	switch key {
	case "m":
		p.mute(true)
	case "u":
		if m.hint == "" && p.canEditFX() {
			p.mute(false)
		}
	case "r":
		p.clearPeaks()
	case "a":
		p.selectPreview(!m.original)
	case "esc":
		if p.selectPreview(true) {
			m.preview = nil
		}
	case "enter":
		if p.selectPreview(false) {
			p.pairs[p.page-delayPage].source = fxSource{slot: m.row + 1, factory: m.factory}
			p.remember(*m.preview)
			p.editNotice = p.pageName() + " · preset kept"
			p.fxMenu = nil
		}
	}
}

func (p panel) previewRows(w int) []string {
	m := p.fxMenu
	name := p.presetAt(m.row).name
	if name == "" {
		name = fmt.Sprintf("User %d", m.row+1)
	}
	side := "Preset"
	if m.original {
		side = "Original"
	}
	state := "Live"
	if p.muted {
		state = "Muted"
	}
	if p.demoTick != nil {
		state += " · Demo"
	}
	warning := p.warningLine()
	if warning == "" {
		warning = "Check levels before unmuting"
		if p.demoTick != nil {
			warning = "Demo · dry meters"
		}
	}
	if m.hint != "" {
		warning = m.hint
	}
	return []string{strong.Render("FX Preview · " + side + " · " + state),
		ansi.Truncate(p.pageName()+" · "+name, w, "…"),
		accent.Render(ansi.Truncate(p.presetSummary(p.stageSettings().FX.WithDefaults(), w), w, "…")),
		p.meterRow("PRE", p.current.Input, p.held.Input, w),
		p.meterRow("POST", p.current.Output, p.held.Output, w),
		ansi.Truncate(warning, w, "…"),
		"u Listen  m Mute  r Clear peaks",
		"a Compare (mutes)  q Quit",
		"Enter Keep preset  Esc Revert"}
}
