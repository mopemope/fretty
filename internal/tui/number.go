package tui

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
)

type numberEntry struct{ text, hint string }
type numberField struct {
	name              string
	value, step, fine float64
	assign            func(float64)
}

func integer(name string, v *int) numberField {
	return numberField{name, float64(*v), 1, 1, func(x float64) { *v = int(x) }}
}

func percent(name string, v *float32) numberField {
	return numberField{name + " %", float64(*v) * 100, 1, .1, func(x float64) { *v = float32(x / 100) }}
}

func decimal(name string, v *float64, step, fine float64) numberField {
	return numberField{name, *v, step, fine, func(x float64) { *v = x }}
}

// The binding points into a private copy. Publish once through the same
// validation and history path as an ordinary edit.
func (p panel) numberTarget(a *ampState) numberField {
	e := p.editor
	v := &a.edit
	if p.page == 0 {
		switch {
		case p.stageMix.active:
			e.page, e.block, e.field = 1, p.mixStages()[p.stageMix.row].index, p.stageMix.field+1
		case p.knob == gainKnob:
			if i, _ := p.gainStage(); i >= 0 {
				return integer("GAIN dB", &v.Blocks[i].AmpGain.DB)
			}
			return numberField{}
		case p.knob == 1:
			e.page, e.field = 2, 1
		case p.knob > 1:
			e.page, e.field = 4, knobIndex(p.knob)
		case p.outputSelected:
			return integer("OUTPUT dB", &a.output)
		default:
			return integer("INPUT dB", &a.input)
		}
	}
	return e.editNumber(v)
}

func (e editor) editNumber(v *dsp.Edit) numberField {
	b := &v.Blocks[e.block]
	fx := v.FX.WithDefaults()
	switch e.page {
	case 1:
		switch e.field {
		case 1:
			return integer("Stage IN dB", &b.InDB)
		case 2:
			return integer("Stage OUT dB", &b.OutDB)
		case 3:
			return percent("Stage Mix", &b.Mix)
		}
	case 2:
		g := &v.Gate
		switch e.field {
		case 1:
			return integer("Threshold dB", &g.Threshold)
		case 2:
			return integer("Hold ms", &g.Hold)
		case 3:
			return integer("Release ms", &g.Release)
		case 4:
			return integer("Range dB", &g.Range)
		}
	case 3:
		band := &b.EQ.Bands[e.band]
		switch e.field {
		case 3:
			return decimal("Frequency Hz", &band.Hz, 10, 1)
		case 4:
			if !cutBand(*band) {
				return decimal("Gain dB", &band.DB, 1, .1)
			}
		case 5:
			return decimal("Q", &band.Q, .1, .01)
		}
	case 4:
		if e.field > 0 {
			return integer(knobNames[e.field+1]+" dB", []*int{nil, &v.Master.Bass, &v.Master.Middle, &v.Master.Treble}[e.field])
		}
	case delayPage:
		v.FX.Delay = fx.Delay
		d := &v.FX.Delay
		switch e.field {
		case 2:
			if d.Sync == "" {
				return integer("Delay ms", &d.TimeMS)
			}
		case 3:
			return percent("Feedback", &d.Feedback)
		case 4:
			return percent("Delay Mix", &d.Mix)
		}
	case compressorPage:
		v.FX.Compressor = fx.Compressor
		c := &v.FX.Compressor
		switch e.field {
		case 1:
			return integer("Threshold dB", &c.Threshold)
		case 2:
			return integer("Ratio", &c.Ratio)
		case 3:
			return integer("Attack ms", &c.Attack)
		case 4:
			n := integer("Release ms", &c.Release)
			n.step = 10
			return n
		case 5:
			return integer("Makeup dB", &c.Makeup)
		}
	case chorusPage:
		v.FX.Chorus = fx.Chorus
		h := &v.FX.Chorus
		switch e.field {
		case 1:
			return decimal("Rate Hz", &h.Rate, .1, .01)
		case 2:
			return integer("Depth %", &h.Depth)
		case 3:
			return percent("Chorus Mix", &h.Mix)
		case 4:
			return integer("Width %", &h.Width)
		}
	}
	return numberField{}
}

func (p *panel) fxLimit(high bool) string {
	c := fxControls[p.page-delayPage][p.field]
	value := c.low
	if high {
		value = c.high
	}
	return p.applyNumber(strconv.FormatFloat(value, 'f', -1, 64), 0)
}

func (p *panel) applyNumber(text string, delta float64) string {
	before := p.ampState()
	next := before
	f := p.numberTarget(&next)
	if f.assign == nil {
		if p.syncedTime(before.edit.FX) {
			return p.fxHint(before.edit.FX)
		}
		return "Select a numeric field"
	}
	var x float64
	if delta == 0 {
		var err error
		x, err = strconv.ParseFloat(text, 64)
		if err != nil || math.IsNaN(x) || math.Abs(x) > 100000 {
			return "Invalid number"
		}
		if f.fine == 1 && math.Trunc(x) != x {
			return "Whole numbers only"
		}
	} else {
		step := f.step
		if math.Abs(delta) == 1 {
			step = f.fine
		}
		x = math.Round((f.value+delta*step)*1e6) / 1e6
		if p.page >= delayPage {
			c := fxControls[p.page-delayPage][p.field]
			x = max(c.low, min(c.high, x))
		}
	}
	f.assign(x)
	if next.input < dsp.MinGainDB || next.input > dsp.MaxGainDB || next.output < dsp.MinGainDB || next.output > dsp.MaxGainDB {
		return "Gain out of range"
	}
	if !p.muted && (delta == 0 || math.Abs(delta) > 1) {
		return p.stopsREC("m Mute first")
	}
	// Resolving a number can fill in a previously absent effect. A step
	// against its default limit must leave the redo stack untouched.
	if p.page >= delayPage && next.edit.FX.WithDefaults() == before.edit.FX.WithDefaults() {
		return ""
	}
	if next.edit != before.edit {
		v := next.edit
		if p.demoTick != nil {
			if v.FX.Validate() != nil {
				return "Out of range"
			}
			if v.Gate.Threshold < -100 || v.Gate.Threshold > 0 || v.Master.Bass < -15 || v.Master.Bass > 15 || v.Master.Middle < -15 || v.Master.Middle > 15 || v.Master.Treble < -15 || v.Master.Treble > 15 {
				return "Out of range"
			}
			for _, b := range v.Blocks {
				if !b.AmpGain.Valid() || b.Mix < 0 || b.Mix > 1 || b.InDB < dsp.MinGainDB || b.InDB > dsp.MaxGainDB || b.OutDB < dsp.MinGainDB || b.OutDB > dsp.MaxGainDB {
					return "Out of range"
				}
			}
			p.demoKnobs = knobSettings{v.Gate.Enabled, [4]int{v.Gate.Threshold, v.Master.Bass, v.Master.Middle, v.Master.Treble}}
			p.demoStages, p.demoFX = v.Blocks, v.FX
		} else if err := p.controls.UpdateLiveEffects(v); err != nil {
			return effectNotice(err, "Out of range · unchanged")
		}
	}
	if next.input != before.input || next.output != before.output {
		p.input, p.output = next.input, next.output
		p.publishGains()
	}
	p.remember(before)
	return ""
}

func (p panel) numberKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	n := p.number
	key := shortcut(msg)
	switch key {
	case "ctrl+c":
		return p.requestQuit(true)
	case "esc":
		p.number = nil
	case "v":
		if !p.muted && !msg.IsRepeat && (p.take.Active || p.take.Preparing) {
			p.stopRecording()
		}
	case "m":
		if !p.muted {
			p.muteFor("Number entry")
		}
	case "enter":
		if !msg.IsRepeat && p.muted {
			n.hint = p.applyNumber(n.text, 0)
			if n.hint == "" {
				p.number = nil
				p.editNotice = ""
				p.saveNotice = ""
			}
		}
	case "backspace":
		if len(n.text) > 0 {
			n.text = n.text[:len(n.text)-1]
		}
	default:
		if p.muted && len(n.text) < 14 && len(msg.Text) == 1 && strings.ContainsAny(msg.Text, "0123456789+-.") {
			n.text += msg.Text
			n.hint = ""
		}
	}
	return p, nil
}

func (p panel) numberLines(w int, state string) []string {
	a := p.ampState()
	f := p.numberTarget(&a)
	lines := []string{"VALUE   " + state, fmt.Sprintf("%s   %.4g", f.name, f.value)}
	lines = append(lines, p.recordingLines(w)...)
	if clip := p.clipHint(); clip != "" {
		lines = append(lines, clip)
	}
	if !p.muted {
		return append(lines, p.stopsREC("m Mute to type"), "Esc Cancel")
	}
	return append(lines, focus.Render("› "+p.number.text+"▏"), p.number.hint, "Enter Apply   Esc Cancel")
}
