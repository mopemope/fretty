package tui

import (
	"fmt"
	"slices"

	"github.com/mopemope/fretty/internal/library"
)

type fxPresetState struct {
	fxBank     *library.FXBank
	presetUndo [len(fxNames)][]fxPresetUndo
}

// Keep destructive edits separate from sound history. An entry restores only
// one group, never a whole bank or settings from another effect.
type fxPresetUndo struct {
	row           int
	before, after fxPreset
}

const maxPresetUndos = 16

// A new save into a deleted slot, a rename, or another session's edit
// invalidates older restores for that slot. Other slots remain independent.
func (p *panel) forgetPreset(row int) {
	i := p.page - delayPage
	p.presetUndo[i] = slices.DeleteFunc(p.presetUndo[i], func(step fxPresetUndo) bool {
		return step.row == row
	})
}

func (p *panel) rememberPreset(row int, before fxPreset) {
	i := p.page - delayPage
	after := p.userPreset(p.fxBank, row)
	if before == after {
		return
	}
	if !p.hasPreset(before.fx) {
		p.forgetPreset(row)
		return
	}
	stack := p.presetUndo[i]
	if len(stack) == maxPresetUndos {
		stack = slices.Delete(stack, 0, 1)
	}
	p.presetUndo[i] = append(stack, fxPresetUndo{row, before, after})
}

func (p *panel) undoPreset() {
	m := p.fxMenu
	i := p.page - delayPage
	stack := p.presetUndo[i]
	if len(stack) == 0 {
		m.hint = "No overwrite or delete to undo"
		return
	}
	last := stack[len(stack)-1]
	bank := m.bank
	if p.userPreset(&bank, last.row) != last.after {
		p.forgetPreset(last.row)
		m.hint = "Slot changed · undo skipped"
		return
	}
	p.copyFX(&bank.Slots[last.row], last.before.fx)
	*p.presetName(&bank.Names[last.row]) = last.before.name
	if p.commitPresets(bank) {
		p.presetUndo[i] = stack[:len(stack)-1]
		m.row = last.row
		m.hint = fmt.Sprintf("Restored %s %d", p.pageName(), m.row+1)
	}
}
