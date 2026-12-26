package tui

import (
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
)

func (p *panel) closeGateLearn() {
	if p.gateLearn != nil {
		p.gateLearn.Cancel()
		p.gateLearn = nil
	}
}

func (p panel) gateKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := shortcut(msg)
	switch key {
	case "ctrl+c", "q":
		p.closeGateLearn()
		return p.requestQuit(key == "ctrl+c")
	case "m", "esc":
		p.closeGateLearn()
		p.muteFor("Manual")
	case "enter":
		g := p.gateLearn
		if msg.IsRepeat || !g.Valid(p.controls) {
			return p, nil
		}
		step, _ := g.Progress()
		if step != dsp.GateDone {
			g.Start()
			return p, nil
		}
		low, _, reason := g.Proposal(p.controls)
		if reason != "" {
			return p, nil
		}
		p.closeGateLearn()
		v := p.controls.Settings()
		if v.Gate.Enabled && v.Gate.Threshold == low {
			p.saveNotice = fmt.Sprintf("Gate already set to %d dB", low)
			return p, nil
		}
		before := p.ampState()
		v.Gate.Enabled, v.Gate.Threshold = true, low
		if err := p.controls.UpdateEffects(v); err != nil {
			p.failureNotice("Gate unchanged")
		} else {
			p.remember(before)
			p.successNotice(fmt.Sprintf("Gate %d dB · Ctrl+Z Undo", low))
		}
	}
	return p, nil
}

func (p panel) gateLines() []string {
	g := p.gateLearn
	lines := []string{"GATE LEARN   MUTED", "Keep input and guitar gain fixed"}
	step, percent := g.Progress()
	if !g.Valid(p.controls) {
		step = dsp.GateDone
	}
	switch step {
	case dsp.GateWaitNoise:
		lines = append(lines, "1/2  Damp all strings", "Enter Measure noise · 2s")
	case dsp.GateNoise:
		lines = append(lines, fmt.Sprintf("Keep strings still · %d%%", percent))
	case dsp.GateWaitNote:
		lines = append(lines, "2/2  Play soft sustained notes", "Enter Measure while playing · 2s")
	case dsp.GateNote:
		lines = append(lines, fmt.Sprintf("Keep playing softly · %d%%", percent))
	case dsp.GateDone:
		low, high, reason := g.Proposal(p.controls)
		if reason != "" {
			lines = append(lines, "No suggestion", reason)
		} else {
			lines = append(lines, fmt.Sprintf("Range %d to %d dB", low, high), fmt.Sprintf("Enter Enable Gate at %d dB", low))
		}
	}
	return append(lines, "Esc Cancel · stays muted")
}
