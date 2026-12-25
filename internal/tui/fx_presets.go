package tui

import (
	"errors"
	"fmt"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

type fxPresetMenu struct {
	bank    library.FXBank
	row     int
	confirm bool
	hint    string
}

func (p *panel) openFXPresets() {
	if !p.muted {
		p.editNotice = "m Mute first · f Presets"
		return
	}
	var bank library.FXBank
	if p.demoTick != nil {
		if p.demoPresets != nil {
			bank = *p.demoPresets
		}
	} else {
		var err error
		bank, err = library.LoadFXPresets()
		if err != nil {
			p.editNotice = "Cannot read FX presets · unchanged"
			return
		}
	}
	p.fxMenu = &fxPresetMenu{bank: bank}
	p.editNotice = ""
}

func (e editor) copyFX(dst *dsp.FX, src dsp.FX) {
	switch e.page {
	case delayPage:
		dst.Delay = src.Delay
	case compressorPage:
		dst.Compressor = src.Compressor
	case chorusPage:
		dst.Chorus = src.Chorus
	}
}

func (e editor) hasPreset(f dsp.FX) bool {
	var selected dsp.FX
	e.copyFX(&selected, f)
	return selected != (dsp.FX{})
}

func (e editor) presetSummary(f dsp.FX) string {
	if !e.hasPreset(f) {
		return ""
	}
	switch e.page {
	case delayPage:
		d := f.Delay
		length := d.Sync
		if length == "" {
			length = fmt.Sprintf("%dms", d.TimeMS)
		}
		pos := "POST"
		if d.Pre {
			pos = "PRE"
		}
		return fmt.Sprintf("%s %s %s FB%.1f%% M%.1f%%", on(d.Enabled), length, pos, 100*d.Feedback, 100*d.Mix)
	case compressorPage:
		c := f.Compressor
		return fmt.Sprintf("%s %ddB %d:1 %d/%dms %+ddB", on(c.Enabled), c.Threshold, c.Ratio, c.Attack, c.Release, c.Makeup)
	default:
		h := f.Chorus
		return fmt.Sprintf("%s %.2fHz Depth%d%% Mix%.1f%%", on(h.Enabled), h.Rate, h.Depth, 100*h.Mix)
	}
}

func (p *panel) fxPresetKey(key string) {
	m := p.fxMenu
	if key == "m" {
		p.muteFor("Manual")
		m.confirm = false
		return
	}
	if !p.muted || !p.canEditFX() {
		p.fxMenu = nil
		return
	}
	if m.confirm {
		m.confirm = false
		if key != "y" {
			return
		}
	} else {
		m.hint = ""
		switch key {
		case "esc", "f":
			p.fxMenu = nil
			return
		case "up", "shift+tab":
			m.row = (m.row + len(m.bank) - 1) % len(m.bank)
			return
		case "down", "tab":
			m.row = (m.row + 1) % len(m.bank)
			return
		case "1", "2", "3", "4", "5", "6":
			m.row = int(key[0] - '1')
			return
		case "enter":
			slot := m.bank[m.row]
			if !p.hasPreset(slot) {
				m.hint = "Empty slot · s Save"
				return
			}
			v := p.stageSettings()
			p.copyFX(&v.FX, slot)
			if p.applyFX(v) {
				p.editNotice = fmt.Sprintf("%s · recalled %d", p.pageName(), m.row+1)
			}
			p.fxMenu = nil
			return
		case "s":
			if p.hasPreset(m.bank[m.row]) {
				m.confirm = true
				return
			}
		default:
			return
		}
	}
	bank := m.bank
	p.copyFX(&bank[m.row], p.stageSettings().FX.WithDefaults())
	if p.demoTick != nil {
		p.demoPresets = &bank
	} else if err := library.SaveFXPresets(m.bank, bank); err != nil {
		m.hint = "Save failed · unchanged"
		if errors.Is(err, library.ErrFXChanged) {
			m.hint = "Presets changed · Esc then f"
		}
		return
	}
	p.editNotice = fmt.Sprintf("%s · saved %d", p.pageName(), m.row+1)
	p.fxMenu = nil
}

func (p panel) fxPresetLines(w int) []string {
	m := p.fxMenu
	title := p.pageName() + " presets · Muted"
	if p.demoTick != nil {
		title += " · Demo"
	}
	lines := []string{strong.Render(title), section("CURRENT  "+p.presetSummary(p.stageSettings().FX.WithDefaults()), w)}
	for i, slot := range m.bank {
		label := p.presetSummary(slot)
		if label == "" {
			label = "Empty"
		}
		row := ansi.Truncate(fmt.Sprintf("%d  %s", i+1, label), w-2, "…")
		if i == m.row {
			row = focus.Render("› " + row)
		} else {
			row = "  " + row
		}
		lines = append(lines, row)
	}
	hint := "1–6 / ↑↓ Select a slot"
	if m.hint != "" {
		hint = m.hint
	}
	if m.confirm {
		return append(lines, accent.Render(fmt.Sprintf("Overwrite %s %d?", p.pageName(), m.row+1)), "y Replace   Esc Cancel")
	}
	return append(lines, hint, "s Save   Enter Recall   Esc Back")
}
