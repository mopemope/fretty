package tui

import (
	"fmt"
	"slices"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

const learnProgram = library.LearnProgram

var learnActions = library.LearnActions()

func (p panel) midiHint() string {
	s := p.browser.session
	if s.ShowError != nil {
		return "MIDI disabled · Show unreadable"
	}
	if len(s.Show.Bindings) > 0 || len(s.Show.Programs) > 0 || s.Show.Channel != 0 {
		return fmt.Sprintf("MIDI Ch %d · F6 MIDI Learn", s.Show.Channel+1)
	}
	return ""
}

func (p panel) holdsSwitch() bool {
	for _, b := range p.browser.session.Show.Bindings {
		if p.holding(b) {
			return true
		}
	}
	return false
}

func (p panel) holding(b library.Binding) bool {
	return p.ccAccepted[b.CC] && !b.Toggle && heldControl(b.Action)
}

func (p panel) learnBlocked() string {
	if p.midiUnavailable {
		return "MIDI unavailable · restart to learn"
	}
	if p.browser.session.MIDIDevice == "" {
		return "Start with --midi to learn"
	}
	return ""
}

func (p panel) learnLines() []string {
	s, m := p.browser.session, p.show
	v := s.Show
	lines := []string{fmt.Sprintf("[ ] Channel %d    ↑↓ Action", v.Channel+1)}
	if i := m.row - len(learnActions); i >= 0 {
		pc := v.Programs[i]
		e, status := s.ResolveRig(pc.Rig)
		return append(lines, fmt.Sprintf("PC %d · %s", pc.PC, status), cleanLabel(e.Name), "Del Restore PC default")
	}
	a := learnActions[m.row]
	b, i := v.Binding(a)
	lines = append(lines, fmt.Sprintf("%d/%d  %s", m.row+1, len(learnActions), a))
	if a == learnProgram {
		lines = append(lines, cleanLabel(p.rigSource.Name), "End View PC assignments")
	} else if i < 0 {
		hint := "No custom CC"
		if cc, ok := factoryCC[a]; ok {
			hint = fmt.Sprintf("Default CC %d", cc)
			for _, x := range v.Bindings {
				if x.CC == int(cc) {
					hint = "CC used by " + x.Action
				}
			}
		}
		lines = append(lines, hint)
	} else {
		if b.Expression() {
			value := fmt.Sprintf("CC %d  %+d to %+d dB", b.CC, b.Low, b.High)
			if b.PercentPedal() {
				value = fmt.Sprintf("CC %d  %d to %d%%", b.CC, b.Low, b.High)
			}
			lines = append(lines, value, "←→ Low    -/+ High")
		} else {
			mode := "Momentary"
			if b.Toggle {
				mode = "Toggle"
			}
			lines = append(lines, fmt.Sprintf("CC %d  %s   t Mode", b.CC, mode))
		}
	}
	if reason := p.learnBlocked(); reason != "" {
		return append(lines, reason)
	}
	return append(lines, "Enter Learn    Del Reset")
}

func (p *panel) learnKey(k string) {
	m, s := p.show, p.browser.session
	v := s.Show
	if k == "[" || k == "]" {
		if k == "[" {
			v.Channel = (v.Channel + 15) % 16
		} else {
			v.Channel = (v.Channel + 1) % 16
		}
		if p.saveShow(v) {
			p.ccDown, p.ccAccepted = [128]bool{}, [128]bool{}
		}
		return
	}
	if m.row >= len(learnActions) {
		return
	}
	a := learnActions[m.row]
	if k == "enter" {
		if p.learnBlocked() != "" {
			return
		}
		if a == learnProgram {
			if !p.savedChain() {
				m.hint = "Save and scan this Rig first"
				return
			}
		}
		m.learning = true
		return
	}
	b, i := v.Binding(a)
	if i < 0 {
		return
	}
	if b.Expression() {
		low, high := b.Limits()
		switch k {
		case "left":
			b.Low = max(low, b.Low-1)
		case "right":
			b.Low = min(b.High, b.Low+1)
		case "-":
			b.High = max(b.Low, b.High-1)
		case "+", "=":
			b.High = min(high, b.High+1)
		default:
			return
		}
	} else if k == "t" {
		b.Toggle = !b.Toggle
	} else {
		return
	}
	v.Bindings = slices.Clone(v.Bindings)
	v.Bindings[i] = b
	p.saveShow(v)
}

func (p *panel) learnEvent(e midiEvent) {
	m := p.show
	if !p.muted || !m.learning || m.learned != nil || p.blurred || p.small() {
		return
	}
	a := learnActions[m.row]
	if e.program != (a == learnProgram) {
		return
	}
	if !e.program && e.number >= 120 {
		return
	}
	n := int(e.number)
	m.learned = &e
	if e.program {
		m.confirm = fmt.Sprintf("Assign PC %d", n)
		if _, i := p.browser.session.Show.Program(n); i >= 0 {
			m.confirm = fmt.Sprintf("Replace PC %d", n)
		}
	} else {
		m.confirm = fmt.Sprintf("Use CC %d", n)
		for action, cc := range factoryCC {
			if cc == e.number && action != a {
				if _, i := p.browser.session.Show.Binding(action); i < 0 {
					m.confirm = fmt.Sprintf("CC %d replaces %s", n, action)
				}
			}
		}
		for _, b := range p.browser.session.Show.Bindings {
			if b.CC == n && b.Action != a {
				m.confirm = fmt.Sprintf("CC %d replaces %s", n, b.Action)
			}
		}
	}
}

func (p *panel) bindMIDI(e midiEvent) {
	v := p.browser.session.Show
	n := int(e.number)
	if e.program {
		v.Programs = slices.DeleteFunc(slices.Clone(v.Programs), func(b library.Program) bool { return b.PC == n })
		v.Programs = append(v.Programs, library.Program{PC: n, Rig: p.rigRef()})
	} else {
		a := learnActions[p.show.row]
		b, _ := v.Binding(a)
		b.CC = n
		v.Bindings = slices.DeleteFunc(slices.Clone(v.Bindings), func(x library.Binding) bool { return x.CC == n || x.Action == a })
		v.Bindings = append(v.Bindings, b)
	}
	if p.saveShow(v) {
		p.ccAccepted = [128]bool{}
	}
}

// Match physical edges before checking modal state. An event used to learn a
// switch, or a press while focus is lost, cannot become a second live press.
func (p panel) dispatchMIDI(e midiEvent) (tea.Model, tea.Cmd) {
	if p.browser == nil || p.midiUnavailable || p.browser.session.ShowError != nil {
		return p, nil
	}
	v := p.browser.session.Show
	if int(e.channel) != v.Channel || e.number > 127 {
		return p, nil
	}
	on := e.value >= 64
	edge, accepted := false, false
	if !e.program {
		edge = p.ccDown[e.number] != on
		p.ccDown[e.number] = on
		accepted = p.ccAccepted[e.number]
		if !on {
			p.ccAccepted[e.number] = false
			// A held effect or tuner owns its release even inside a menu.
			// A press suppressed by a modal never owns a release.
			if accepted {
				for _, b := range v.Bindings {
					if b.CC == int(e.number) && !b.Toggle && heldControl(b.Action) {
						p.setSwitch(b, false)
						return p, nil
					}
				}
			}
		}
	}
	blocked := p.gateLearn != nil || p.practicing() || p.show != nil || p.settings != nil || p.fxMenu != nil ||
		p.number != nil || p.palette != nil || p.inputNotice != "" || p.pendingInput != nil || p.helpSearch != nil ||
		p.confirm != nil || p.chooser != nil || p.tone != nil
	// A pedal moved while its events were suppressed has no reliable prior
	// position. Never use that gap as a crossing on return to Play.
	if !e.program && p.outputPedal.seen && e.number == p.outputPedal.cc && (blocked || !p.canPerform()) {
		p.outputPedal = outputPedal{}
	}
	if blocked {
		if p.show != nil && !p.practicing() {
			p.learnEvent(e)
		}
		return p, nil
	}
	if !e.program {
		for _, b := range v.Bindings {
			if b.CC == int(e.number) {
				if !on && !accepted && !b.Expression() {
					return p, nil
				}
				return p.mappedCC(e, b, edge, on)
			}
		}
		// A reassigned control no longer listens to its old CC.
		for _, b := range v.Bindings {
			if cc, ok := factoryCC[b.Action]; ok && cc == e.number {
				return p, nil
			}
		}
		if e.playPedal() && (!edge || !on) {
			return p, nil
		}
	}
	return p.midi(e)
}

var factoryCC = map[string]byte{
	"Output": 7, "Input": 11, "Tuner": 64, "Next Rig": 80, "Previous Rig": 81,
	"Slot 1": ccRig1, "Slot 2": ccRig2, "Slot 3": ccRig3, "Drums": ccDrums, "Click": ccClick, "Record": ccRecord,
	"Stage 1": 20, "Stage 2": 21, "Stage 3": 22, "Stage 4": 23, "Stage 5": 24, "Stage 6": 25, "Stage 7": 26, "Stage 8": 27,
}

// Never activate a bypassed effect by moving an expression pedal.
func (p *panel) expressionPedal(e midiEvent, b library.Binding) {
	if b.Action == "Input" || b.Action == "Output" {
		p.expressionGain(e, b.Action == "Output", b.Low, b.High)
		return
	}
	edit := p.controls.Settings()
	span := int(e.value) * (b.High - b.Low)
	mix := float32(b.Low*127+span) / 12700
	step := b.Low + (span+63)/127
	switch b.Action {
	case "Delay Mix":
		if !edit.FX.Delay.Enabled || edit.FX.Delay.Mix == mix {
			return
		}
		edit.FX.Delay.Mix = mix
	case "Chorus Mix":
		if !edit.FX.Chorus.Enabled || edit.FX.Chorus.Mix == mix {
			return
		}
		edit.FX.Chorus.Mix = mix
	case "Chorus Depth":
		if !edit.FX.Chorus.Enabled || edit.FX.Chorus.Depth == step {
			return
		}
		edit.FX.Chorus.Depth = step
	case "Tremolo Depth":
		if !edit.FX.Tremolo.Enabled || edit.FX.Tremolo.Depth == step {
			return
		}
		edit.FX.Tremolo.Depth = step
	case "Drive Mix":
		if !edit.FX.Drive.Enabled || edit.FX.Drive.Mix == step {
			return
		}
		// A Drive fade can block the Makeup change on release or
		// disconnect, even if a Scene enabled the compressor before
		// a press and release arrive in the same burst.
		if c := edit.FX.Compressor; c.Enabled && c.Makeup != 0 {
			if binding, i := p.browser.session.Show.Binding("Compressor"); i >= 0 && !binding.Toggle {
				return
			}
		}
		edit.FX.Drive.Mix = step
	case "Amp Gain":
		i, _ := p.gainStage()
		if i < 0 || edit.Blocks[i].Bypass || edit.Blocks[i].AmpGain.DB == step {
			return
		}
		edit.Blocks[i].AmpGain.DB = step
	default:
		return
	}
	p.publishPedalEdit(edit)
}

func (p panel) mappedCC(e midiEvent, b library.Binding, edge, on bool) (tea.Model, tea.Cmd) {
	a := b.Action
	replaceRig := (a == "Next Rig" || a == "Previous Rig") && p.browser.midiTarget != nil
	if !p.canPerform() && !replaceRig && !(a == "Tuner" && p.tuning() && p.browser.inactive() && !p.blurred && !p.small() && !p.help && p.rhythm == nil && p.rigSlots == nil) {
		return p, nil
	}
	if b.Expression() {
		p.expressionPedal(e, b)
		return p, nil
	}
	if !edge {
		return p, nil
	}
	if (midiEvent{number: factoryCC[a]}).playPedal() {
		if !p.playingView() || a == "Record" && (!p.canRecord() || p.muted) || (a == "Click" || a == "Drums") && (p.latest == nil || p.muted) {
			return p, nil
		}
	}
	if on {
		p.ccAccepted[e.number] = true
	}
	if heldControl(a) {
		if on {
			p.setSwitch(b, true)
		}
		return p, nil
	}
	// Momentary sends one high edge per press. A latching controller
	// alternates high/low on consecutive presses for one-shot actions.
	if !on && !b.Toggle {
		return p, nil
	}
	switch a {
	case "Scene A", "Scene B", "Scene C":
		return p.recallScene(int(a[len(a)-1] - 'A')), nil
	case "Next song":
		return p.stepSong(1)
	case "Previous song":
		return p.stepSong(-1)
	}
	if cc, ok := factoryCC[a]; ok {
		e.number, e.value = cc, 127
		return p.midi(e)
	}
	return p, nil
}

// A new Rig must not receive releases for effects on the old Rig.
// Carry latching navigation across both fades and stopped restarts.
func (p panel) handoffPedals() {
	s := p.browser.session
	for _, b := range s.Show.Bindings {
		if b.Toggle && !heldControl(b.Action) && p.ccAccepted[b.CC] {
			s.LatchedCC[b.CC] = true
		}
	}
}

func heldControl(a string) bool {
	cc := factoryCC[a]
	return a == "Delay" || a == "Compressor" || a == "Chorus" || a == "Tremolo" || a == "Tuner" || cc >= 20 && cc < 28
}

func (p *panel) setSwitch(b library.Binding, on bool) {
	if b.Action == "Tuner" {
		if p.latest != nil && (b.Toggle || on != p.tuning()) {
			p.switchTuner()
		}
		return
	}
	edit := p.controls.Settings()
	if !p.editSwitch(&edit, b, on) {
		return
	}
	p.publishPedalEdit(edit)
}

func (p *panel) publishPedalEdit(edit dsp.Edit) {
	if err := p.controls.UpdateLiveEffects(edit); err != nil {
		p.failureNotice(err.Error())
	} else {
		p.edits = ampHistory{}
		if c := p.chooser; c != nil && c.saveRig && !c.loading {
			c.changes = p.saveChanges()
		}
	}
}

// Use the same switch polarity for live input and a private Library draft.
func (p panel) editSwitch(edit *dsp.Edit, b library.Binding, on bool) bool {
	defaults := edit.FX.WithDefaults()
	var flag *bool
	switch b.Action {
	case "Delay":
		edit.FX.Delay = defaults.Delay
		flag = &edit.FX.Delay.Enabled
	case "Compressor":
		edit.FX.Compressor = defaults.Compressor
		flag = &edit.FX.Compressor.Enabled
	case "Tremolo":
		edit.FX.Tremolo = defaults.Tremolo
		flag = &edit.FX.Tremolo.Enabled
	case "Chorus":
		edit.FX.Chorus = defaults.Chorus
		flag = &edit.FX.Chorus.Enabled
	default:
		i := int(factoryCC[b.Action]) - 20
		if i < 0 || i >= len(p.rig.Blocks) {
			return false
		}
		flag = &edit.Blocks[i].Bypass
		on = !on
	}
	if b.Toggle {
		on = !*flag
	}
	if *flag == on {
		return false
	}
	*flag = on
	return true
}
