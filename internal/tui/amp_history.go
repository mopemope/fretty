package tui

import (
	"fmt"
	"time"

	"github.com/mopemope/fretty/internal/dsp"
)

// Only the UI owns history. Keep parameter values, never processors, assets,
// transport state or the saved baseline. A replacement stream gets a new panel.
const maxAmpEdits = 64

type ampState struct {
	input, output, otherInput, otherOutput int
	memoryB                                bool
	edit                                   dsp.Edit
	pairs                                  fxPairs
}

type ampHistory struct {
	undo, redo      []*ampState
	lastKey         string
	held            bool
	notice, pending string
	until           time.Time
}

func (h *ampHistory) onKey(key string, repeat bool) {
	if !repeat || key != h.lastKey {
		h.held = false
		h.lastKey = key
	}
	if key != h.pending {
		h.pending = ""
	}
	if !repeat || (key != "ctrl+z" && key != "ctrl+y" && key != h.pending) {
		h.notice = ""
	}
}

func (h *ampHistory) interrupt() {
	h.held, h.pending, h.notice = false, "", ""
}

func (p *panel) ampState() ampState {
	v := p.stageSettings()
	if p.demoTick != nil {
		k := p.demoKnobs
		v.Gate.Enabled, v.Gate.Threshold = k.enabled, k.db[0]
		v.Master.Bass, v.Master.Middle, v.Master.Treble = k.db[1], k.db[2], k.db[3]
	}
	return ampState{p.input, p.output, p.otherInput, p.otherOutput, p.memoryB, v, p.pairs}
}

// Only a successful change starts a group. Repeated arrows retain the
// original value, while separate taps remain separate undo steps.
func (p *panel) remember(before ampState) {
	h := &p.edits
	if h.held || before == p.ampState() {
		return
	}
	if len(h.undo) == maxAmpEdits {
		copy(h.undo, h.undo[1:])
		h.undo = h.undo[:maxAmpEdits-1]
	}
	step := before
	h.undo = append(h.undo, &step)
	h.redo = nil
	h.held = true
}

func (a *ampState) raisesGain(b *ampState) bool {
	if b.input > a.input+1 || b.output > a.output+1 {
		return true
	}
	makeup := func(c dsp.Compressor) int {
		if !c.Enabled {
			return 0
		}
		return c.Makeup
	}
	xDrive, yDrive := a.edit.FX.Drive, b.edit.FX.Drive
	// Clipping, filtering and dry blend make the peak change signal-dependent.
	if xDrive != yDrive && (xDrive.Enabled || yDrive.Enabled) {
		return true
	}
	if makeup(b.edit.FX.Compressor) > makeup(a.edit.FX.Compressor)+1 {
		return true
	}
	for i := range a.edit.Blocks {
		x, y := &a.edit.Blocks[i], &b.edit.Blocks[i]
		if y.AmpTone.Presence > x.AmpTone.Presence+1 || y.AmpTone.Resonance > x.AmpTone.Resonance+1 ||
			y.InDB > x.InDB+1 || y.OutDB > x.OutDB+1 || y.AmpGain.DB > x.AmpGain.DB+1 || y.AmpGain.TrimDB() > x.AmpGain.TrimDB()+1 {
			return true
		}
	}
	return false
}

func (h *ampHistory) confirmGain(key, shortcut string, raises bool) bool {
	now := time.Now()
	confirmed := h.pending == key && now.Before(h.until)
	h.pending = ""
	h.until = now.Add(2 * time.Second)
	if raises && !confirmed {
		h.pending = key
		h.notice = shortcut + " again to raise gain"
		return false
	}
	return true
}

func (p *panel) applyHistory(key string) {
	h := &p.edits
	from, to := &h.undo, &h.redo
	action, shortcut := "Undo", "Ctrl+Z"
	if key == "ctrl+y" {
		from, to = &h.redo, &h.undo
		action, shortcut = "Redo", "Ctrl+Y"
	}
	p.editNotice = ""
	if len(*from) == 0 {
		h.pending = ""
		h.until = time.Now().Add(2 * time.Second)
		h.notice = "Nothing to undo"
		if key == "ctrl+y" {
			h.notice = "Nothing to redo"
		}
		return
	}
	i := len(*from) - 1
	target := (*from)[i]
	current := p.ampState()
	// A grouped gain change can restore dozens of dB in one keystroke.
	if !h.confirmGain(key, shortcut, !p.muted && current.raisesGain(target)) {
		return
	}
	gainsChanged := current.input != target.input || current.output != target.output
	joint := gainsChanged && current.edit != target.edit && p.demoTick == nil
	if current.edit != target.edit {
		v := target.edit
		if p.demoTick != nil {
			p.demoKnobs = knobSettings{v.Gate.Enabled, [4]int{v.Gate.Threshold, v.Master.Bass, v.Master.Middle, v.Master.Treble}}
			p.demoStages, p.demoFX = v.Blocks, v.FX
		} else if joint {
			if err := p.controls.UpdateEffectsAndGains(v, target.input, target.output); err != nil {
				h.notice = effectNotice(err, action+" failed · unchanged")
				return
			}
		} else if err := p.controls.UpdateLiveEffects(v); err != nil {
			h.notice = effectNotice(err, action+" failed · unchanged")
			return
		}
	}
	if gainsChanged {
		if !joint {
			if err := p.setGains(target.input, target.output); err != nil {
				h.notice = err.Error()
				return
			}
		}
		p.input, p.output = target.input, target.output
	}
	p.pairs = target.pairs
	p.otherInput, p.otherOutput, p.memoryB = target.otherInput, target.otherOutput, target.memoryB
	(*from)[i] = nil
	*from = (*from)[:i]
	*to = append(*to, &current)
	h.notice = action + " " + current.changeLabel(target)
}

func (a *ampState) changeLabel(b *ampState) string {
	db := func(name string, x, y int) string { return fmt.Sprintf("%s %+d → %+d dB", name, x, y) }
	x, y := &a.edit, &b.edit
	for i, pair := range a.pairs {
		if pair.b != b.pairs[i].b {
			return fxNames[i] + " A/B"
		}
		if pair.source != b.pairs[i].source {
			return fxNames[i] + " preset"
		}
		if pair != b.pairs[i] {
			return fxNames[i] + " copy"
		}
	}
	switch {
	case a.memoryB != b.memoryB:
		if b.memoryB {
			return "Gain A → B"
		}
		return "Gain B → A"
	case a.input != b.input:
		return db("Input", a.input, b.input)
	case a.output != b.output:
		return db("Output", a.output, b.output)
	case x.FX.Delay != y.FX.Delay:
		return "Digital Delay"
	case x.FX.Compressor != y.FX.Compressor:
		return "Compressor"
	case x.FX.Tremolo != y.FX.Tremolo:
		return "Tremolo"
	case x.FX.Drive != y.FX.Drive:
		return "Drive"
	case x.FX.Chorus != y.FX.Chorus:
		return "Chorus"
	case x.Pitch != y.Pitch:
		return fmt.Sprintf("Pitch %+d → %+d st", x.Pitch.Semitones, y.Pitch.Semitones)
	case x.Gate.Enabled != y.Gate.Enabled:
		return "Gate " + on(y.Gate.Enabled)
	case x.Gate.Threshold != y.Gate.Threshold:
		return db("Gate", x.Gate.Threshold, y.Gate.Threshold)
	case x.Gate.Hold != y.Gate.Hold:
		return fmt.Sprintf("Hold %d → %d ms", x.Gate.Hold, y.Gate.Hold)
	case x.Gate.Release != y.Gate.Release:
		return fmt.Sprintf("Release %d → %d ms", x.Gate.Release, y.Gate.Release)
	case x.Gate.Range != y.Gate.Range:
		return db("Range", x.Gate.Range, y.Gate.Range)
	case x.Master.Bass != y.Master.Bass:
		return db("Bass", x.Master.Bass, y.Master.Bass)
	case x.Master.Middle != y.Master.Middle:
		return db("Middle", x.Master.Middle, y.Master.Middle)
	case x.Master.Treble != y.Master.Treble:
		return db("Treble", x.Master.Treble, y.Master.Treble)
	case x.Master.DC != y.Master.DC:
		return "DC block " + on(y.Master.DC)
	}
	for i := range x.Blocks {
		u, v := &x.Blocks[i], &y.Blocks[i]
		if *u == *v {
			continue
		}
		name := fmt.Sprintf("Stage %d", i+1)
		switch {
		case u.AmpGain.DB != v.AmpGain.DB:
			return db(name+" GAIN", u.AmpGain.DB, v.AmpGain.DB)
		case u.AmpGain.Compensate != v.AmpGain.Compensate:
			return name + " Level trim " + on(v.AmpGain.Compensate)
		case u.AmpTone.Presence != v.AmpTone.Presence:
			return db(name+" Presence", u.AmpTone.Presence, v.AmpTone.Presence)
		case u.AmpTone.Resonance != v.AmpTone.Resonance:
			return db(name+" Resonance", u.AmpTone.Resonance, v.AmpTone.Resonance)
		case u.InDB != v.InDB:
			return db(name+" IN", u.InDB, v.InDB)
		case u.OutDB != v.OutDB:
			return db(name+" OUT", u.OutDB, v.OutDB)
		case u.Mix != v.Mix:
			return fmt.Sprintf("%s Mix %.0f → %.0f%%", name, u.Mix*100, v.Mix*100)
		case u.Bypass != v.Bypass:
			return name + " " + on(!v.Bypass)
		default:
			return name + " EQ"
		}
	}
	return "Gain A/B"
}
