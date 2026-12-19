package tui

import (
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/library"
)

func (c *chooser) pedalHint() string {
	if c.stage != pedalStage || len(c.namTargets) == 0 {
		return ""
	}
	if c.addPedal {
		return "Tab Replace · Enter Add muted"
	}
	if len(c.namTargets) == 1 {
		return "+ Add · End Remove"
	}
	return "+ Add · Tab Target · [ ] Move muted"
}

func (p *panel) setPedalAdd(add bool) {
	c := p.chooser
	c.addPedal, c.status = add, ""
	if p.demoTick == nil {
		c.filter()
	} else if add {
		c.visible = c.visible[:len(c.visible)-1]
	} else {
		c.visible = append(c.visible, removePedal)
	}
	if !slices.Contains(c.visible, c.selected) {
		c.selected = c.visible[0]
	}
	c.list.reset(c.visible)
}

// Move the complete stage, including its ID and the latest live edits.
// Never swap pedals between parallel paths or across a split or merge.
func (p panel) movePedal(step int) (tea.Model, tea.Cmd) {
	c := p.chooser
	next := c.namRow + step
	if next < 0 || next >= len(c.namTargets) {
		c.status = "No pedal in that direction"
		return p, nil
	}
	i, j := c.namTargets[c.namRow], c.namTargets[next]
	if p.demoTick != nil {
		p.mute(true)
		p.demoPedals = slices.Clone(p.demoPedals)
		p.demoPedals[i], p.demoPedals[j] = p.demoPedals[j], p.demoPedals[i]
		p.demoStages[i], p.demoStages[j] = p.demoStages[j], p.demoStages[i]
		p.stageMix = stageMixFocus{}
		p.closeChooser()
		return p, nil
	}
	p.refreshRecording()
	if p.take.Busy() {
		c.status = "Stop recording and wait for save"
		return p, nil
	}
	q := p.ampSnapshot()
	blocks := q.Rig.Blocks
	if blocks[i].Branch != blocks[j].Branch {
		c.status = "Cannot move between branches"
		return p, nil
	}
	blocks[i], blocks[j] = blocks[j], blocks[i]
	result := p.beginCapture()
	bypass := p.controls.Bypassed()
	return p, func() tea.Msg {
		ready, err := library.Prepare(q)
		if err != nil {
			result.err = err
			return result
		}
		ready.Mono.SetBypass(bypass)
		result.next.Preset, result.next.Mono = ready.Preset, ready.Mono
		return result
	}
}
