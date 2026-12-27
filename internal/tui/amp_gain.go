package tui

import (
	"fmt"

	"github.com/mopemope/fretty/internal/dsp"
)

const (
	gainKnob      = 2
	presenceKnob  = 6
	resonanceKnob = 7
)

func toneKnob(knob int) bool { return knob == presenceKnob || knob == resonanceKnob }

func ampKnob(key string) int {
	switch key {
	case "2":
		return gainKnob
	case "P", "shift+p":
		return presenceKnob
	case "R", "shift+r":
		return resonanceKnob
	}
	return 0
}

func ampField(b *dsp.BlockEdit, knob int) (*int, int) {
	switch knob {
	case presenceKnob:
		return &b.AmpTone.Presence, dsp.MaxAmpToneDB
	case resonanceKnob:
		return &b.AmpTone.Resonance, dsp.MaxAmpToneDB
	default:
		return &b.AmpGain.DB, dsp.MaxAmpGainDB
	}
}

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
		return fmt.Sprintf("2 Next amp · Enter trim %s", on(!g.Compensate))
	}
	if g.Compensate {
		return fmt.Sprintf("Trim %+.1f dB · Enter Off", g.TrimDB())
	}
	return "Enter Level trim ON"
}

func (p *panel) ampKnobKey(key string, repeat bool) bool {
	i, multi := p.gainStage()
	if i < 0 {
		return false
	}
	if knob := ampKnob(key); knob != 0 {
		if !repeat {
			if multi && p.knob == knob {
				n := len(p.rig.Blocks)
				for {
					i = (i + 1) % n
					if p.rig.Blocks[i].IsAmp() {
						break
					}
				}
			}
			p.gainIndex, p.knob, p.editNotice = i, knob, ""
		}
		return true
	}
	if repeat && (key == "0" || key == "enter") {
		return true
	}
	v := p.stageSettings()
	b := &v.Blocks[i]
	db, limit := ampField(b, p.knob)
	before := *b
	switch key {
	case "0":
		if !p.confirmGainReset(knobNames[p.knob-1], *db) {
			return true
		}
		*db = 0
	case "enter":
		if p.knob != gainKnob {
			return true
		}
		b.AmpGain.Compensate = !b.AmpGain.Compensate
	case "left", "right":
		delta := 1
		if key == "left" {
			delta = -1
		}
		*db = max(-limit, min(limit, *db+delta))
	default:
		return false
	}
	p.editNotice = ""
	if before == *b {
		return true
	}
	defer p.remember(p.ampState())
	if p.demoTick != nil {
		p.demoStages = v.Blocks
	} else if err := p.controls.UpdateEffects(v); err != nil {
		p.editNotice = effectNotice(err, "Amp unchanged")
	}
	return true
}

func (p panel) knobHint() string {
	if i, _ := p.gainStage(); i >= 0 {
		return "1–5 Knobs"
	}
	return "1, 3–5 Knobs"
}

func (p panel) knobHeading() string {
	if i, _ := p.gainStage(); i >= 0 {
		return "GATE · GAIN & EQ"
	}
	return "GATE & EQ"
}
