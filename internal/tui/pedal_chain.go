package tui

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/library"
)

func (c *chooser) pedalPosition() string {
	if c.afterAmp {
		return "Add after amp · POST"
	}
	return "Add before amp · PRE"
}

func pedalSide(i, amp int) string {
	if i > amp {
		return "POST"
	}
	return "PRE"
}

func pedalLabel(i, amp int, name string) string {
	return fmt.Sprintf("Pedal #%d · %s · %s", i+1, pedalSide(i, amp), name)
}

func (c *chooser) pedalHint() string {
	if c.stage != pedalStage {
		return ""
	}
	if len(c.namTargets) == 0 {
		return "1 Add PRE · 2 Add POST"
	}
	if c.addPedal {
		return "1 PRE · 2 POST · Tab Replace"
	}
	return "1/+ PRE  2 POST  Tab  [ ] Move muted"
}

func (p *panel) setPedalAdd(add bool) {
	c := p.chooser
	c.afterAmp = false
	if c.scanning {
		// finishScan rebuilds the list using the requested side.
		c.addPedal = add && len(c.namTargets) > 0
		return
	}
	c.status = ""
	if c.addPedal == add || len(c.namTargets) == 0 {
		return
	}
	c.addPedal = add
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
	amp, _ := library.PedalTargets(p.switchBlocks())
	i := c.namTargets[c.namRow]
	next := c.namRow + step
	j := amp
	if next >= 0 && next < len(c.namTargets) {
		other := c.namTargets[next]
		if (i < amp) == (other < amp) {
			j = other
		}
	}
	if j == amp && i+step != amp {
		c.status = "No adjacent pedal or amp"
		return p, nil
	}
	if p.demoTick != nil {
		p.mute(true)
		if j == amp {
			p.demoPre -= step
		} else {
			p.demoPedals = slices.Clone(p.demoPedals)
			p.demoPedals[c.namRow], p.demoPedals[next] = p.demoPedals[next], p.demoPedals[c.namRow]
		}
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
