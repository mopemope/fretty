package tui

import (
	"errors"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

type fxPresetMenu struct {
	preview         *ampState
	original        bool
	bank            library.FXBank
	row             int
	factory, detail bool
	confirm         string
	input           *fieldInput
	text            string
	hint            string
}

func (p *panel) openFXPresets() {
	if !p.muted {
		p.editNotice = "m Mute first · f Presets"
		return
	}
	var bank library.FXBank
	if p.demoTick != nil {
		if p.fxBank != nil {
			bank = *p.fxBank
		}
	} else {
		var err error
		bank, err = library.LoadFXPresets()
		if err != nil {
			p.editNotice = "Cannot read FX presets · unchanged"
			return
		}
		p.fxBank = &bank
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
	case tremoloPage:
		dst.Tremolo = src.Tremolo
	case drivePage:
		dst.Drive = src.Drive
	case chorusPage:
		dst.Chorus = src.Chorus
	}
}

func (e editor) hasPreset(f dsp.FX) bool {
	var selected dsp.FX
	e.copyFX(&selected, f)
	return selected != (dsp.FX{})
}

func (e editor) presetModes(f dsp.FX) string {
	if e.page == compressorPage && f.Compressor.Smooth {
		return " Smooth"
	}
	if e.page != delayPage {
		return ""
	}
	modes := ""
	if f.Delay.KeepDry {
		modes += " Keep Dry"
	}
	if f.Delay.Trails {
		modes += " Trails"
	}
	if f.Delay.QuickSwitch {
		modes += " Quick"
	}
	if f.Delay.Damping > 0 {
		modes += fmt.Sprintf(" D%d%%", f.Delay.Damping)
	}
	return modes
}

var shortDelayModes = strings.NewReplacer(" Keep Dry", " Dry", " Trails", " Tr", " Quick", " Q")

func (e editor) presetSummary(f dsp.FX, width int) string {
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
		base := on(d.Enabled) + " " + length + " " + pos
		modes := e.presetModes(f)
		levels := fmt.Sprintf(" FB%.1f%% M%.1f%%", 100*d.Feedback, 100*d.Mix)
		if len(base+modes) > width {
			return base + shortDelayModes.Replace(modes)
		}
		if len(base+levels+modes) > width {
			return base + modes
		}
		return base + levels + modes
	case tremoloPage:
		t := f.Tremolo
		return fmt.Sprintf("%s %.2fHz D%d%% S%d%%", on(t.Enabled), t.Rate, t.Depth, t.Shape)
	case drivePage:
		d := f.Drive
		if d.TightHz != 0 {
			return fmt.Sprintf("%s G%d T%d L%d M%d%% HP%d", on(d.Enabled), d.GainDB, d.ToneHz, d.LevelDB, d.Mix, d.TightHz)
		}
		return fmt.Sprintf("%s G%d T%dHz L%d M%d%%", on(d.Enabled), d.GainDB, d.ToneHz, d.LevelDB, d.Mix)
	case compressorPage:
		c := f.Compressor
		mode := on(c.Enabled) + e.presetModes(f)
		full := fmt.Sprintf("%s %ddB %d:1 %d/%dms %+ddB", mode, c.Threshold, c.Ratio, c.Attack, c.Release, c.Makeup)
		if c.Smooth && len(full) > width {
			return fmt.Sprintf("%s %ddB %d:1 %+ddB", mode, c.Threshold, c.Ratio, c.Makeup)
		}
		return full
	default:
		h := f.Chorus
		if h.Width > 0 {
			return fmt.Sprintf("%s %.2fHz D%d%% M%.1f%% W%d%%", on(h.Enabled), h.Rate, h.Depth, h.Mix*100, h.Width)
		}
		return fmt.Sprintf("%s %.2fHz Depth%d%% Mix%.1f%%", on(h.Enabled), h.Rate, h.Depth, 100*h.Mix)
	}
}

func (e editor) presetName(n *library.FXNames) *string {
	switch e.page {
	case delayPage:
		return &n.Delay
	case compressorPage:
		return &n.Compressor
	case drivePage:
		return &n.Drive
	case tremoloPage:
		return &n.Tremolo
	default:
		return &n.Chorus
	}
}

func (p panel) presetAt(row int) fxPreset {
	m := p.fxMenu
	if m.factory {
		return factoryPresets[p.page-delayPage][row]
	}
	return p.userPreset(&m.bank, row)
}

func (e editor) userPreset(bank *library.FXBank, row int) fxPreset {
	var fx dsp.FX
	e.copyFX(&fx, bank.Slots[row])
	return fxPreset{*e.presetName(&bank.Names[row]), fx}
}

func (m *fxPresetMenu) count() int {
	if m.factory {
		return len(factoryPresets[0])
	}
	return len(m.bank.Slots)
}

func (p *panel) fxPresetKey(msg tea.KeyPressMsg) {
	m, key := p.fxMenu, shortcut(msg)
	if m.preview != nil {
		p.previewKey(key)
		return
	}
	if !p.muted || !p.canEditFX() {
		p.fxMenu = nil
		return
	}
	if m.input != nil {
		switch key {
		case "esc":
			m.input = nil
		case "enter":
			if msg.IsRepeat {
				return
			}
			bank := m.bank
			if !p.hasPreset(bank.Slots[m.row]) {
				p.copyFX(&bank.Slots[m.row], p.stageSettings().FX.WithDefaults())
			}
			*p.presetName(&bank.Names[m.row]) = strings.TrimSpace(m.text)
			changed := p.userPreset(&bank, m.row) != p.presetAt(m.row)
			if p.commitPresets(bank) {
				if changed {
					p.forgetPreset(m.row)
				}
				m.input = nil
				m.hint = "Preset saved"
			}
		default:
			m.text = m.input.edit(m.text, msg, 96)
		}
		return
	}
	m.hint = ""
	if key == "m" {
		p.muteFor("Manual")
		m.confirm = ""
		return
	}
	if action := m.confirm; action != "" {
		m.confirm = ""
		if key == "y" {
			p.writePreset(action == "Delete")
		}
		return
	}
	n := m.count()
	selected := p.presetAt(m.row)
	switch key {
	case "esc", "f":
		if m.detail {
			m.detail = false
		} else {
			p.fxMenu = nil
		}
	case "left", "right":
		m.factory = !m.factory
		m.row = 0
	case "d":
		m.detail = !m.detail
	case "up", "shift+tab":
		m.row = (m.row + n - 1) % n
	case "down", "tab":
		m.row = (m.row + 1) % n
	case "1", "2", "3", "4", "5", "6":
		if i := int(key[0] - '1'); i < n {
			m.row = i
		}
	case "p", "enter":
		if !p.hasPreset(selected.fx) {
			m.hint = "Empty slot · s Save"
			return
		}
		if key == "p" {
			p.beginFXPreview()
			return
		}
		v := p.stageSettings()
		p.copyFX(&v.FX, selected.fx)
		pair := p.pairs[p.page-delayPage]
		pair.source = fxSource{slot: m.row + 1, factory: m.factory}
		if p.applyFX(v, pair) {
			label := selected.name
			if label == "" {
				label = fmt.Sprint(m.row + 1)
			}
			p.editNotice = fmt.Sprintf("%s · recalled %s", p.pageName(), label)
		}
		p.fxMenu = nil
	case "n", "delete", "s", "ctrl+z":
		if m.factory {
			m.hint = "Read only · Enter to recall"
			return
		}
		switch key {
		case "ctrl+z":
			p.undoPreset()
		case "n":
			m.text = selected.name
			m.input = &fieldInput{}
		case "delete":
			if p.hasPreset(selected.fx) {
				m.confirm = "Delete"
			} else {
				m.hint = "Empty slot · s Save"
			}
		case "s":
			if p.hasPreset(selected.fx) {
				m.confirm = "Overwrite"
			} else {
				p.writePreset(false)
			}
		}
	}
}

func (p *panel) writePreset(remove bool) {
	m := p.fxMenu
	bank := m.bank
	if remove {
		p.copyFX(&bank.Slots[m.row], dsp.FX{})
		*p.presetName(&bank.Names[m.row]) = ""
	} else {
		p.copyFX(&bank.Slots[m.row], p.stageSettings().FX.WithDefaults())
	}
	before := p.presetAt(m.row)
	if !p.commitPresets(bank) {
		return
	}
	p.rememberPreset(m.row, before)
	if remove {
		m.hint = fmt.Sprintf("Deleted %s %d", p.pageName(), m.row+1)
	} else {
		p.editNotice = fmt.Sprintf("%s · saved %d", p.pageName(), m.row+1)
		if p.hasPreset(before.fx) && before != p.presetAt(m.row) {
			p.editNotice = fmt.Sprintf("Saved %d · f then Ctrl+Z to undo", m.row+1)
		}
		p.fxMenu = nil
	}
}

func (p *panel) commitPresets(bank library.FXBank) bool {
	m := p.fxMenu
	if p.demoTick == nil {
		if err := library.SaveFXPresets(m.bank, bank); err != nil {
			m.hint = "Save failed · unchanged"
			if errors.Is(err, library.ErrFXChanged) {
				m.hint = "Presets changed · reopen with f"
			}
			return false
		}
	}
	p.fxBank = &bank
	m.bank = bank
	return true
}

func (p panel) fxPresetLines(w int) []string {
	m := p.fxMenu
	if m.preview != nil {
		return p.previewRows(w)
	}
	current := p.stageSettings().FX.WithDefaults()
	selected := p.presetAt(m.row)
	title := p.pageName() + " · User"
	if m.factory {
		title = p.pageName() + " · Factory"
	}
	title += " · Muted"
	if p.demoTick != nil {
		title += " · Demo"
		if ansi.StringWidth(title) > w {
			title = strings.TrimPrefix(title, "Digital ")
		}
	}
	lines := []string{strong.Render(title)}
	if m.input != nil {
		fx, prompt, hint := selected.fx, "RENAME", "Blank clears the name"
		if !p.hasPreset(fx) {
			fx, prompt, hint = current, "SAVE AS", "Blank saves without a name"
		}
		if m.hint != "" {
			hint = accent.Render(m.hint)
		}
		return append(lines, section(fmt.Sprintf("%s  ·  Slot %d", prompt, m.row+1), w),
			p.presetSummary(fx, w), focus.Render(m.input.view(m.text, w)), hint, "Enter Save   Esc Cancel")
	}
	var diff saveChanges
	if p.hasPreset(selected.fx) {
		diff.fxPage(p.editor, "", current, selected.fx)
		if len(diff) == 0 {
			diff = append(diff, "No changes")
		}
	}
	if m.detail {
		lines = append(lines, section(strings.TrimSpace(fmt.Sprintf("Slot %d  %s", m.row+1, selected.name)), w))
		if len(diff) == 0 {
			lines = append(lines, "Empty slot")
		} else {
			lines = append(lines, diff...)
		}
	} else {
		summary := p.presetSummary(current, w-5)
		if len(summary)+12 <= w {
			lines = append(lines, section("CURRENT  "+summary, w))
		} else {
			lines = append(lines, accent.Render("Now")+"  "+summary)
		}
		// Leave room for the longest summary, including units and the slot number.
		for i := range m.count() {
			item := p.presetAt(i)
			const minName = 15
			available := w - 5
			if item.name != "" {
				available -= minName + 2
			}
			label := p.presetSummary(item.fx, available)
			nameWidth := min(24, w-7-ansi.StringWidth(label))
			if label == "" {
				label = "Empty"
			} else if item.name != "" {
				if nameWidth >= minName {
					name := ansi.Truncate(item.name, nameWidth, "…")
					label = name + strings.Repeat(" ", nameWidth-ansi.StringWidth(name)+2) + label
				} else {
					modes := p.presetModes(item.fx)
					if p.page == delayPage && len(modes)+minName > w-5 {
						modes = shortDelayModes.Replace(modes)
					}
					label = ansi.Truncate(item.name, w-5-len(modes), "…") + modes
				}
			}
			row := ansi.Truncate(fmt.Sprintf("%d  %s", i+1, label), w-2, "…")
			if i == m.row {
				row = focus.Render("› " + row)
			} else {
				row = "  " + row
			}
			lines = append(lines, row)
		}
		if len(diff) > 0 && len(lines)+len(diff)+3 <= p.height {
			lines = append(lines, section("CURRENT → SELECTED", w))
			lines = append(lines, diff...)
		}
	}
	if m.confirm != "" {
		return append(lines, accent.Render(fmt.Sprintf("%s %s %d?", m.confirm, p.pageName(), m.row+1)), "y Confirm   Esc Cancel")
	}
	hint, keys := "←→ Factory  n Rename  Del Delete", "s Save  Enter Recall  d Diff  Esc"
	if !p.hasPreset(selected.fx) {
		hint = "←→ Factory  ↑↓ Select  n Save as"
	} else if w >= 50 {
		hint = "1–6 / ↑↓ Select   " + hint
	}
	if m.factory {
		hint, keys = "←→ User  ↑↓ Select  Read only", "Enter Recall   d Diff   Esc Back"
	}
	if m.detail {
		hint, keys = "Current → Selected", "↑↓ Select   Enter Recall   Esc Back"
	}
	if p.hasPreset(selected.fx) {
		if ansi.StringWidth(hint+"  p Preview") <= w {
			hint += "  p Preview"
		} else if m.factory {
			hint = "←→ User  Read only  p Preview"
		} else {
			hint = "←→ Factory  n Name  Del  p Preview"
		}
	}
	if m.hint != "" {
		hint = m.hint
	}
	if stack := p.presetUndo[p.page-delayPage]; !m.factory && len(stack) > 0 {
		undo := fmt.Sprintf("Ctrl+Z Undo %d", stack[len(stack)-1].row+1)
		if ansi.StringWidth(keys+"   "+undo) <= w {
			keys += "   " + undo
		} else if len(lines)+3 <= p.height {
			lines = append(lines, undo)
		} else {
			keys = "s Save  Enter  d Diff  " + undo
		}
	}
	return append(lines, hint, keys)
}
