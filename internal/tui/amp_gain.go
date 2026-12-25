package tui

import (
	"fmt"

	"github.com/mopemope/fretty/internal/dsp"
)

const gainKnob = 8

// The default target follows the first amp, even when there are pedals
// upstream. Repeated presses cycle the amp stages in processing order.
func (p panel) gainStage() (index int, multiple bool) {
	if p.demoTick != nil {
		if p.demoNoAmp {
			return -1, false
		}
		return p.demoPre, false
	}
	if !p.hasEffects {
		return -1, false
	}
	if p.rig == nil {
		if p.rigSource.ModelFile != "" {
			return 0, false
		}
		return -1, false
	}
	index = -1
	for i, b := range p.rig.Blocks {
		if !b.IsAmp() {
			continue
		}
		if index < 0 {
			index = i
		} else {
			multiple = true
		}
		if i == p.gainIndex {
			index = i
		}
	}
	return
}

func (p panel) gainHint() string {
	i, multi := p.gainStage()
	if i < 0 {
		return ""
	}
	g := p.stageSettings().Blocks[i].AmpGain
	if multi {
		return fmt.Sprintf("8 Next amp · Enter trim %s", on(!g.Compensate))
	}
	if g.Compensate {
		return fmt.Sprintf("Trim %+.1f dB · Enter Off", g.TrimDB())
	}
	return "Enter Level trim ON"
}

func (p *panel) ampGainKey(key string, repeat bool) bool {
	i, multi := p.gainStage()
	if i < 0 {
		return false
	}
	if key == "8" {
		if !repeat {
			if multi && p.knob == gainKnob {
				n := len(p.rig.Blocks)
				for {
					i = (i + 1) % n
					if p.rig.Blocks[i].IsAmp() {
						break
					}
				}
			}
			p.gainIndex, p.knob, p.editNotice = i, gainKnob, ""
		}
		return true
	}
	if repeat && (key == "0" || key == "enter") {
		return true
	}
	v := p.stageSettings()
	g := &v.Blocks[i].AmpGain
	before := *g
	switch key {
	case "0":
		if !p.confirmGainReset("GAIN", g.DB) {
			return true
		}
		g.DB = 0
	case "enter":
		g.Compensate = !g.Compensate
	case "left", "right":
		delta := 1
		if key == "left" {
			delta = -1
		}
		g.DB = max(-dsp.MaxAmpGainDB, min(dsp.MaxAmpGainDB, g.DB+delta))
	default:
		return false
	}
	p.editNotice = ""
	if before == *g {
		return true
	}
	defer p.remember(p.ampState())
	if p.demoTick != nil {
		p.demoStages = v.Blocks
	} else if err := p.controls.UpdateEffects(v); err != nil {
		p.editNotice = effectNotice(err, "Gain unchanged")
	}
	return true
}

func (p panel) knobHint() string {
	if i, _ := p.gainStage(); i >= 0 {
		return "1–4 Knobs  8 GAIN"
	}
	return "1–4 Knobs"
}

func (p panel) knobHeading() string {
	if i, _ := p.gainStage(); i >= 0 {
		return "GATE · GAIN & EQ"
	}
	return "GATE & EQ"
}
