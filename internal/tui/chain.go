package tui

import (
	"fmt"
	"path/filepath"
	"slices"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/library"
)

var chainDirection = map[string]string{"left": "up", "right": "down", "up": "right", "down": "left"}

// Chain and Mix share the same ordered rows and control edits. In the
// horizontal chain, arrows follow the cards instead of the vertical table.
func (p panel) chainKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.Keystroke()
	if !p.stageMix.chain {
		if !msg.IsRepeat {
			p.stageMix = stageMixFocus{active: true, chain: true}
		}
		return p, nil
	}
	stage := p.mixStages()[p.stageMix.row]
	i := stage.index
	kind := switchKind(p.switchBlocks()[i])
	switch key {
	case "left", "right", "up", "down":
		p.stageMixKey(chainDirection[key], msg.IsRepeat)
	case "space", " ":
		if !msg.IsRepeat {
			p.toggleBlock(i)
		}
	case "enter":
		if !msg.IsRepeat {
			cmd := p.chooseBlock(i, kind)
			return p, cmd
		}
	case "delete":
		if !msg.IsRepeat {
			p.chooser = &chooser{removeAt: i + 1, wait: spinner.New()}
		}
	case "[", "]":
		if kind != pedalSwitch || msg.IsRepeat {
			return p, nil
		}
		_, targets := library.PedalTargets(p.switchBlocks())
		row := slices.Index(targets, i)
		if row < 0 {
			p.saveNotice = "Outside the amp pedal chain"
			return p, nil
		}
		c := &chooser{stage: pedalStage, namTargets: targets, namRow: row, wait: spinner.New()}
		step := 1
		if key == "[" {
			step = -1
		}
		return p.movePedal(c, step)
	}
	return p, nil
}

func (p *panel) chooseBlock(i, kind int) tea.Cmd {
	blocks := p.switchBlocks()
	if p.demoTick != nil {
		p.openDemoChoices([switchCount]string{"p", "n", "c"}[kind])
		if kind == pedalSwitch {
			c := p.chooser
			c.namRow = slices.Index(c.namTargets, i)
			c.selected = namChoice{path: blocks[i].File}
			// Match the Amp chooser. Without an amp, PRE and POST have no anchor.
			c.replaceOnly = p.demoNoAmp
		}
		return nil
	}
	if kind == cabSwitch {
		cmd := p.openChooser(true)
		p.chooser.cabIndex = i
		return cmd
	}
	c := &chooser{stage: ampStage, namTargets: library.AmpTargets(blocks), wait: spinner.New()}
	if kind == pedalSwitch {
		c.stage = pedalStage
		amp, targets := library.PedalTargets(blocks)
		c.namTargets = targets
		c.replaceOnly = amp < 0
		if !slices.Contains(c.namTargets, i) {
			c.namTargets = []int{i}
			c.replaceOnly = true
		}
	}
	c.namRow = slices.Index(c.namTargets, i)
	p.chooser = c
	return p.scanChoices()
}

func (p panel) removeLines(state string) []string {
	c := p.chooser
	blocks := p.switchBlocks()
	b := blocks[c.removeAt-1]
	question := fmt.Sprintf("Remove %d %s?", c.removeAt, switchNames[switchKind(b)])
	hint := "y Remove muted  Esc Cancel"
	if len(blocks) == 1 {
		hint = "y Switch to dry muted  Esc Cancel"
	}
	if c.loading {
		hint = "Esc Cancel"
	}
	lines := []string{accent.Render("CHAIN") + "  " + state, question, cleanLabel(filepath.Base(b.File))}
	lines = append(lines, p.chooserAlerts(p.contentWidth())...)
	if p.take.Busy() {
		return append(lines, p.blockedHint())
	}
	if len(blocks) == 1 && p.ampUnsaved() {
		lines = append(lines, "Unsaved · Dry discards edits")
	}
	return append(lines, c.status, hint)
}

func (p panel) removeBlock() (tea.Model, tea.Cmd) {
	c := p.chooser
	i := c.removeAt - 1
	blocks := p.switchBlocks()
	if p.demoTick != nil {
		p.muteFor("Load")
		p.saveNotice = "Stage removed"
		p.removeDemoBlock(i)
		p.stageMix = stageMixFocus{}
		p.closeChooser()
		return p, nil
	}
	p.refreshRecording()
	if p.take.Busy() {
		c.status = "Stop recording and wait for save"
		return p, nil
	}
	if len(blocks) == 1 {
		if p.amp.Prepare == nil {
			c.status = "Dry switch unavailable"
			return p, nil
		}
		return p.loadCapture("", "")
	}
	if p.rig == nil && switchKind(blocks[i]) == cabSwitch {
		c.cab = true
		return p.loadCapture("", "")
	}
	q := p.ampSnapshot()
	q.Rig.Blocks = slices.Delete(q.Rig.Blocks, i, i+1)
	return p.prepareSnapshot(q)
}
