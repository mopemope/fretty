package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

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
	case b.Kind == "ir" && (b.Role == "cab" || b.Role == "" || b.Role == "unknown"):
		return cabSwitch
	}
	return -1
}

func (p panel) demoHasStage(k int) bool {
	return k == ampSwitch || k == pedalSwitch && p.demoPedal != "" || k == cabSwitch && p.demoCab != ""
}

func (p *panel) switchStage(k int) {
	if p.demoTick != nil {
		if p.demoHasStage(k) {
			p.demoStages[k].Bypass = !p.demoStages[k].Bypass
		}
		return
	}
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
	edit := p.controls.Settings()
	edit.Blocks[i].Bypass = !edit.Blocks[i].Bypass
	if err := p.controls.UpdateEffects(edit); err != nil {
		p.saveNotice = "Stage unchanged"
	}
}

func (p *panel) pickerKey(msg tea.KeyPressMsg) {
	picker := p.chooser.bypass
	switch msg.Keystroke() {
	case "up", "down", "home", "end":
		picker.row = picker.list.move(msg, picker.row, p.height-3)
	case "enter":
		p.toggleBlock(picker.indices[picker.row])
		p.closeChooser()
	}
}

func (p panel) pickerLines(w int, state string) []string {
	picker := p.chooser.bypass
	edit := p.controls.Settings()
	lines := []string{accent.Render("Stage bypass") + "  " + state}
	lines = append(lines, picker.list.lines(picker.row, w, min(p.height-3, len(picker.indices)), func(i, _ int) string {
		b := p.switchBlocks()[i]
		return fmt.Sprintf("%d %-3s %s · %s", i+1, on(!edit.Blocks[i].Bypass), cleanLabel(b.ID), cleanLabel(filepath.Base(b.File)))
	})...)
	return append(lines, "↑↓ Select  Enter Toggle  Esc Back", "m Mute  q Quit")
}

// Count enabled stages when a key opens a picker instead of toggling directly.
func (p panel) stageSummary() string {
	if p.demoTick == nil && len(p.switchBlocks()) == 0 {
		return ""
	}
	var count, enabled [switchCount]int
	if p.demoTick != nil {
		for k := range switchNames {
			if p.demoHasStage(k) {
				count[k] = 1
				if !p.demoStages[k].Bypass {
					enabled[k]++
				}
			}
		}
	} else {
		edit := p.controls.Settings()
		for i, b := range p.switchBlocks() {
			if k := switchKind(b); k >= 0 {
				count[k]++
				if !edit.Blocks[i].Bypass {
					enabled[k]++
				}
			}
		}
	}
	var items []string
	for k, name := range switchNames {
		if count[k] == 0 {
			continue
		}
		label := on(enabled[k] > 0)
		if count[k] > 1 {
			label = fmt.Sprintf("%d/%d", enabled[k], count[k])
		}
		items = append(items, fmt.Sprintf("%d %s %s", 5+k, name, label))
	}
	return strings.Join(items, "  ")
}
