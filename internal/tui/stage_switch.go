package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

const firstStageKey = 6

const (
	pedalSwitch = iota
	ampSwitch
	cabSwitch
	switchCount
)

var switchNames = [switchCount]string{"Pedal", "Amp", "Cab"}

type stagePicker struct {
	indices []int
	row     int
	list    rows[int]
}

func (p panel) switchBlocks() []dsp.Block {
	if p.demoTick != nil {
		return p.demoBlocks()
	}
	if p.amp == nil || p.amp.Disabled != "" {
		return nil
	}
	if p.rig != nil {
		return p.rig.Blocks
	}
	return p.amp.Blocks
}

func switchKind(b dsp.Block) int {
	switch {
	case b.Kind == "nam" && b.Role == "pedal":
		return pedalSwitch
	case library.IsAmp(b):
		return ampSwitch
	case b.IsCabIR():
		return cabSwitch
	}
	return -1
}

func (p panel) stageSettings() dsp.Edit {
	if p.demoTick != nil {
		return dsp.Edit{Blocks: p.demoStages, FX: p.demoFX}
	}
	return p.controls.Settings()
}

func (p *panel) switchStage(k int) {
	var indices []int
	for i, b := range p.switchBlocks() {
		if switchKind(b) == k {
			indices = append(indices, i)
		}
	}
	switch len(indices) {
	case 0:
		return
	case 1:
		p.toggleBlock(indices[0])
	default:
		picker := &stagePicker{indices: indices}
		picker.list.reset(indices)
		p.chooser = &chooser{bypass: picker}
	}
}

func (p *panel) toggleBlock(i int) {
	defer p.remember(p.ampState())
	if p.demoTick != nil {
		p.demoStages[i].Bypass = !p.demoStages[i].Bypass
		return
	}
	edit := p.stageSettings()
	edit.Blocks[i].Bypass = !edit.Blocks[i].Bypass
	if err := p.controls.UpdateLiveEffects(edit); err != nil {
		p.failureNotice("Stage unchanged")
	}
}

func (p *panel) pickerKey(msg tea.KeyPressMsg) {
	picker := p.chooser.bypass
	switch msg.Keystroke() {
	case "up", "down", "home", "end":
		picker.row = picker.list.move(msg, picker.row, p.height-3-len(p.chooserAlerts(p.contentWidth())))
	case "enter":
		p.toggleBlock(picker.indices[picker.row])
		p.closeChooser()
	}
}

func (p panel) pickerLines(w int, state string) []string {
	picker := p.chooser.bypass
	edit := p.stageSettings()
	lines := []string{accent.Render("Stage bypass") + "  " + state}
	lines = append(lines, p.chooserAlerts(w)...)
	lines = append(lines, picker.list.lines(picker.row, w, min(p.height-len(lines)-2, len(picker.indices)), func(i, _ int) string {
		b := p.switchBlocks()[i]
		if p.demoTick != nil {
			return fmt.Sprintf("%d %-3s %s", i+1, on(!edit.Blocks[i].Bypass), b.ID)
		}
		return fmt.Sprintf("%d %-3s %s · %s", i+1, on(!edit.Blocks[i].Bypass), cleanLabel(b.ID), cleanLabel(filepath.Base(b.File)))
	})...)
	return append(lines, "↑↓ Select  Enter Toggle  Esc Back", "m Mute  q Quit")
}

// Count enabled stages when a key opens a picker instead of toggling directly.
func (p panel) stageCounts() (count, enabled [switchCount]int) {
	edit := p.stageSettings()
	for i, b := range p.switchBlocks() {
		if k := switchKind(b); k >= 0 {
			count[k]++
			if !edit.Blocks[i].Bypass {
				enabled[k]++
			}
		}
	}
	return
}

func (p panel) stageSummary() string {
	count, enabled := p.stageCounts()
	var items []string
	for k, name := range switchNames {
		if count[k] == 0 {
			continue
		}
		label := on(enabled[k] > 0)
		if count[k] > 1 {
			label = fmt.Sprintf("%d/%d", enabled[k], count[k])
		}
		items = append(items, fmt.Sprintf("%d %s %s", firstStageKey+k, name, label))
	}
	return strings.Join(items, "  ")
}
