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
	low, high         float64
	assign            func(float64)
}

func integer(name string, v *int, low, high float64) numberField {
	return numberField{name, float64(*v), 1, 1, low, high, func(x float64) { *v = int(x) }}
}

func percent(name string, v *float32, high float64) numberField {
	// A float32 fraction can be off by up to 0.000003 percentage points.
	// Remove that noise before stepping, without rounding typed input.
	value := math.Round(float64(*v)*1e7) / 1e5
	return numberField{name + " %", value, 1, .1, 0, high, func(x float64) { *v = float32(x / 100) }}
}

func decimal(name string, v *float64, step, fine, low, high float64) numberField {
	return numberField{name, *v, step, fine, low, high, func(x float64) { *v = x }}
}

// Every label with a unit ends in a space and that unit.
func (f numberField) rangeLabel() (string, string) {
	if f.name == "Tight Hz" {
		return "Tight", "0 or 60–180 Hz"
	}
	name, unit := f.name, ""
	if i := strings.LastIndexByte(name, ' '); i >= 0 {
		name, unit = name[:i], name[i:]
	}
	return name, fmt.Sprintf("%g–%g%s", f.low, f.high, unit)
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
		case p.knob == gainKnob || toneKnob(p.knob):
			if i, _ := p.gainStage(); i >= 0 {
				field, limit := ampField(&v.Blocks[i], p.knob)
				return integer(knobNames[p.knob-1]+" dB", field, -float64(limit), float64(limit))
			}
			return numberField{}
		case p.knob == 1:
			e.page, e.field = 2, 1
		case p.knob > 1:
			e.page, e.field = 4, knobIndex(p.knob)
		case p.outputSelected:
			return integer("OUTPUT dB", &a.output, dsp.MinGainDB, dsp.MaxGainDB)
		default:
			return integer("INPUT dB", &a.input, dsp.MinGainDB, dsp.MaxGainDB)
		}
	}
	return e.editNumber(v)
}

func (e editor) editNumber(v *dsp.Edit) numberField {
	b := &v.Blocks[e.block]
	switch e.page {
	case 1:
		switch e.field {
		case 1:
			return integer("Stage IN dB", &b.InDB, dsp.MinGainDB, dsp.MaxGainDB)
		case 2:
			return integer("Stage OUT dB", &b.OutDB, dsp.MinGainDB, dsp.MaxGainDB)
		case 3:
			return percent("Stage Mix", &b.Mix, 100)
		}
	case 2:
		g := &v.Gate
		switch e.field {
		case 1:
			return integer("Threshold dB", &g.Threshold, dsp.MinGateThresholdDB, 0)
		case 2:
			return integer("Hold ms", &g.Hold, 0, dsp.MaxGateHoldMS)
		case 3:
			return integer("Release ms", &g.Release, dsp.MinGateReleaseMS, dsp.MaxGateReleaseMS)
		case 4:
			return integer("Range dB", &g.Range, 0, dsp.MaxGateRangeDB)
		}
	case 3:
		band := &b.EQ.Bands[e.band]
		switch e.field {
		case 3:
			return decimal("Frequency Hz", &band.Hz, 10, 1, dsp.MinEQHz, dsp.MaxEQHz)
		case 4:
			if !cutBand(*band) {
				return decimal("Gain dB", &band.DB, 1, .1, -dsp.MaxEQGainDB, dsp.MaxEQGainDB)
			}
		case 5:
			return decimal("Q", &band.Q, .1, .01, dsp.MinBandQ, dsp.MaxBandQ)
		}
	case 4:
		if e.field > 0 {
			return integer(knobNames[e.field+1]+" dB", []*int{nil, &v.Master.Bass, &v.Master.Middle, &v.Master.Treble}[e.field], -dsp.MaxEQGainDB, dsp.MaxEQGainDB)
		}
	default:
		return e.fxNumber(&v.FX)
	}
	return numberField{}
}

func (e editor) fxNumber(v *dsp.FX) numberField {
	fx := v.WithDefaults()
	switch e.page {
	case delayPage:
		v.Delay = fx.Delay
		d := &v.Delay
		switch e.field {
		case 2:
			if d.Sync == "" {
				return integer("Delay ms", &d.TimeMS, dsp.MinDelayMS, dsp.MaxDelayMS)
			}
		case 3:
			return percent("Feedback", &d.Feedback, 100*dsp.MaxDelayFeedback)
		case 4:
			return percent("Delay Mix", &d.Mix, 100)
		case 5:
			return integer("Damping %", &d.Damping, 0, 100)
		}
	case compressorPage:
		v.Compressor = fx.Compressor
		c := &v.Compressor
		switch e.field {
		case 1:
			return integer("Threshold dB", &c.Threshold, dsp.MinCompressorThresholdDB, 0)
		case 2:
			return integer("Ratio", &c.Ratio, dsp.MinCompressorRatio, dsp.MaxCompressorRatio)
		case 3:
			return integer("Attack ms", &c.Attack, dsp.MinAttackMS, dsp.MaxAttackMS)
		case 4:
			n := integer("Release ms", &c.Release, dsp.MinCompressorReleaseMS, dsp.MaxCompressorReleaseMS)
			n.step = 10
			return n
		case 6:
			return integer("Makeup dB", &c.Makeup, -dsp.MaxMakeupDB, dsp.MaxMakeupDB)
		}
	case tremoloPage:
		v.Tremolo = fx.Tremolo
		t := &v.Tremolo
		switch e.field {
		case 1:
			return decimal("Rate Hz", &t.Rate, .1, .01, .1, 15)
		case 2:
			return integer("Depth %", &t.Depth, 0, 100)
		case 3:
			return integer("Shape %", &t.Shape, 0, 100)
		}
	case drivePage:
		v.Drive = fx.Drive
		d := &v.Drive
		switch e.field {
		case 1:
			return integer("Gain dB", &d.GainDB, 0, 30)
		case 2:
			f := integer("Tone Hz", &d.ToneHz, 500, 16000)
			f.step = 100
			return f
		case 3:
			return integer("Level dB", &d.LevelDB, -36, 0)
		case 4:
			return integer("Mix %", &d.Mix, 0, 100)
		case 5:
			f := integer("Tight Hz", &d.TightHz, 0, 180)
			f.step = 10
			return f
		}
	case chorusPage:
		v.Chorus = fx.Chorus
		h := &v.Chorus
		switch e.field {
		case 1:
			return decimal("Rate Hz", &h.Rate, .1, .01, dsp.MinChorusHz, dsp.MaxChorusHz)
		case 2:
			return integer("Depth %", &h.Depth, 0, 100)
		case 3:
			return percent("Chorus Mix", &h.Mix, 100)
		case 4:
			return integer("Width %", &h.Width, 0, 100)
		}
	}
	return numberField{}
}

func (p *panel) fxLimit(high bool) string {
	fx := p.stageSettings().FX
	f := p.fxNumber(&fx)
	value := f.low
	if high {
		value = f.high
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
		if err != nil || math.IsNaN(x) || math.IsInf(x, 0) {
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
			x = max(f.low, min(f.high, x))
		}
	}
	if p.page == drivePage && p.field == 5 && x > 0 && x < 60 {
		if delta == 0 {
			return "Tight 0 or 60–180 Hz"
		}
		x = 0
		if delta > 0 {
			x = 60
		}
	}
	if x < f.low || x > f.high {
		_, bounds := f.rangeLabel()
		return "Enter " + bounds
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
			if v.Gate.Threshold < dsp.MinGateThresholdDB || v.Gate.Threshold > 0 ||
				v.Master.Bass < -dsp.MaxEQGainDB || v.Master.Bass > dsp.MaxEQGainDB ||
				v.Master.Middle < -dsp.MaxEQGainDB || v.Master.Middle > dsp.MaxEQGainDB ||
				v.Master.Treble < -dsp.MaxEQGainDB || v.Master.Treble > dsp.MaxEQGainDB {
				return "Out of range"
			}
			for _, b := range v.Blocks {
				if !b.AmpGain.Valid() || !b.AmpTone.Valid() || b.Mix < 0 || b.Mix > 1 || b.InDB < dsp.MinGainDB || b.InDB > dsp.MaxGainDB || b.OutDB < dsp.MinGainDB || b.OutDB > dsp.MaxGainDB {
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
		if err := p.setGains(next.input, next.output); err != nil {
			return err.Error()
		}
		p.input, p.output = next.input, next.output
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
			n.hint = ""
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
	name, bounds := f.rangeLabel()
	lines := []string{"VALUE   " + state, fmt.Sprintf("%s %s · Now %.4g", name, bounds, f.value)}
	lines = append(lines, p.recordingLines(w)...)
	lines = p.appendWarning(lines)
	if !p.muted {
		return append(lines, p.stopsREC("m Mute to type"), "Esc Cancel")
	}
	return append(lines, focus.Render("› "+p.number.text+"▏"), p.number.hint, "Enter Apply   Esc Cancel")
}
