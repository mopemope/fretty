package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

func (p panel) canHelp() bool {
	return !p.small() && !p.blurred && p.browser.inactive()
}

func (b *browser) inactive() bool {
	return b == nil || !b.visible && !b.busy && !b.switching && b.exitAction == "" && b.showList() && b.session.Return == nil
}

func (p panel) canGoBack() bool {
	return p.canHelp() && p.comparison == nil && (p.tuning() || p.page != 0)
}

func (p panel) screenName() string {
	switch {
	case p.comparison != nil:
		return "Compare"
	case p.tuning():
		return "Tuner"
	case p.stageMix.chain:
		return "Chain"
	case p.stageMix.active:
		return "Mix"
	case p.page >= delayPage:
		return fmt.Sprintf("%s %d/3", p.pageName(), p.page-delayPage+1)
	case p.page != 0:
		return fmt.Sprintf("%s %d/4", pageNames[p.page], p.page)
	default:
		return "Amp"
	}
}

// Pack whole actions only, including on terminals with wide glyphs.
func packKeys(w int, actions ...string) []string {
	var rows []string
	for _, a := range actions {
		if a == "" {
			continue
		}
		i := len(rows) - 1
		if i >= 0 && ansi.StringWidth(rows[i]+"  "+a) <= w {
			rows[i] += "  " + a
		} else {
			rows = append(rows, a)
		}
	}
	return rows
}

func (p panel) libraryActions() []string {
	var keys []string
	if p.browser != nil && p.browser.session.Return == nil {
		suffix := ""
		if p.take.Active || p.take.Preparing {
			suffix = " stops REC"
		}
		keys = append(keys, "i Open Library (muted)"+suffix)
		if !p.muted && p.browser.session.Evaluate != nil {
			keys = append(keys, "g Open Live Library"+suffix)
		}
	}
	return keys
}

func (p panel) playActions() []string {
	var keys []string
	if p.latest != nil {
		hint := "t Tuner"
		if p.take.Active || p.take.Preparing {
			hint += " stops REC"
		}
		keys = append(keys, hint)
	}
	if p.rig != nil && p.page == 0 {
		hint := "e Edit"
		if p.take.Active || p.take.Preparing {
			hint += " stops REC"
		}
		keys = append(keys, hint)
	}
	if p.page == 0 && p.canEditFX() {
		hint := "F5 FX"
		if p.take.Active || p.take.Preparing {
			hint += " stops REC"
		}
		keys = append(keys, hint)
	}
	if p.canPractice() {
		keys = append(keys, "Ctrl+P Practice")
	}
	if p.canPerform() {
		keys = append(keys, "F6 Show  F7–9 Scenes")
	}
	if p.canRecord() && !p.take.Busy() {
		if p.muted {
			keys = append(keys, "Unmute with u before recording")
		} else {
			keys = append(keys, "v Record  Shift+V DI (30s)")
		}
	}
	return keys
}

type helpFilter struct {
	input fieldInput
	query string
}

func (p *panel) filterHelp(msg tea.Msg) {
	f := p.helpSearch
	f.query = f.input.edit(f.query, msg, 128)
	p.helpTop = 0
}

func (p panel) helpHeader(w int, state string) []string {
	lines := []string{"Help / " + p.screenName() + "  " + state, "Esc or ? Close  m Mute  q Quit"}
	if f := p.helpSearch; f != nil {
		lines[1] = "m Mute before typing  Esc Cancel"
		if p.take.Active || p.take.Preparing {
			lines[1] = "m stops REC to type  Esc Cancel"
		}
		if p.muted {
			lines[1] = "Find " + f.input.view(f.query, w-5)
		}
	} else if ansi.StringWidth(lines[0]+"  / Find") <= w {
		lines[0] += "  / Find"
	}
	lines = append(lines, p.recordingLines(w)...)
	if hint := p.clipHint(); hint != "" {
		lines = append(lines, "CLIP "+hint)
	}
	return lines
}

func (p panel) helpBody(w int) []string {
	var lines []string
	switch {
	case p.comparison != nil:
		if p.comparison.Blind {
			lines = append(lines, "Enter Reveal A/B identities")
			if p.comparison.Loudness {
				lines = append(lines, "f Prefer current before reveal", "Listen to both, y Save to profile", "n Cancel  Enter Reveal without vote")
			}
		}
		play := "c Switch A/B  u Play from start"
		if p.comparison.singleRig() {
			play = "u Start loop from beginning"
		}
		lines = append(lines, play, "←→ Output  0 Reset  r Clear peaks", "Live gain increase: 0 twice in 2s")
	case p.tuning():
		lines = append(lines, "Esc Back / t Back  u Unmute dry", "F6 Guide  0 Chromatic  1–6 Lock", "d Drop D  F7/F8 A4 −/+  F9 440 Hz", "r Clear peaks")
	default:
		// Describe the panel after Help closes, using the same availability
		// checks as the key handlers. Only this view's copy changes.
		p.help = false
		switch {
		case p.page >= delayPage:
			lines = append(lines, "F5 Next FX  Esc Back to Amp", "↑↓ / Tab Select  ←→ Change", "Sync uses F10 Rhythm tempo", "1/8. = dotted eighth")
		case p.page != 0:
			lines = append(lines, "e Next  Esc Back to Amp  j/l Stage", "↑↓ / Tab Select  ←→ Change")
		case p.stageMix.chain:
			lines = append(lines, "←→ Stage  Tab Field  ↑↓ Adjust", "Space On/Off  Enter Replace", "Del Remove  0 Reset  Esc Done", "Live gain increase: 0 twice in 2s")
			if p.chainPedalSelected() {
				lines = append(lines, "[ ] Move pedal")
			}
		case p.stageMix.active:
			lines = append(lines, "↑↓ Stage  Tab Field  ←→ Adjust", "0 Reset  x / Enter / Esc Done", "Live gain increase: 0 twice in 2s")
		case p.knob != 0:
			lines = append(lines, "←→ 1 dB  0 Reset  ↑↓ Gains  Esc Done")
		default:
			if p.hasEffects && p.controls.Bypassed() {
				lines = append(lines, p.bypassHint())
			}
			lines = append(lines, "↑↓ / Tab Select  ←→ 1 dB  0 → 0 dB", "Live gain increase: 0 twice in 2s", "F12 Play view · Esc Back")
		}
		if p.page == 0 && p.canToneDown() && !p.controls.Bypassed() {
			lines = append(lines, "Tap j  Tone Down  Half → Full → Off", "Half step: E → E♭   Full step: E → D", "All strings shift together")
		}
		if p.latest != nil {
			lines = append(lines, "u Unmute then k Click / d Rock drums")
			if !p.stageMix.chain {
				lines = append(lines, "[ Slower   ] Faster  (40–240 BPM)")
			}
			lines = append(lines, ", Quieter  . Louder  (1 dB)", "Tempo and volumes auto-save on exit", "F10 then Tab selects Click / Drums", "4/4 · Same key stops, other swaps")
		}
		if p.hasGainMemory() && p.page == 0 {
			lines = append(lines, "a Switch gain A/B · [ ] marks active", "Only INPUT and OUTPUT switch.")
			if !p.stageMix.active {
				lines = append(lines, "Rigs save both pairs and selection.", "↓ then ← lowers OUTPUT. a compares.")
			}
		}
		if p.page == 0 {
			if p.latest != nil {
				lines = append(lines, "F10 Rhythm · D Next drum pattern", "{ } ±10 BPM · Space Tap in Rhythm")
			}
			if p.browser != nil && !p.browser.session.Offline && p.rig != nil {
				lines = append(lines, "F6 Scenes / Setlist / MIDI Learn", "Ctrl+←/→ Previous / next song")
			}
			if p.practice != nil {
				lines = append(lines, "Ctrl+P Practice · WAV / loop / speed")
			}
			lines = append(lines, p.ampHelp()...)
		}
		lines = append(lines, "F1 Go to a panel after closing Help")
		if p.canOpenRigSlots() {
			lines = append(lines, "o Tones  F11 Recall a Rig slot", "F12 Play → F2/F3/F4 Rig 1/2/3")
			if p.browser.session.MIDIDevice != "" {
				if hint := p.midiHint(); hint != "" {
					lines = append(lines, hint)
				} else {
					lines = append(lines, "Play MIDI CC82–84 Rigs 1–3", "85 Drums  86 Click  87 Record")
				}
			}
		}
		lines = append(lines, packKeys(w, append(p.libraryActions(), p.playActions()...)...)...)
		lines = append(lines, "u Unmute  r Clear peaks")
		if p.hasEffects {
			if !p.controls.Bypassed() {
				lines = append(lines, "b Bypass")
			} else if p.page != 0 {
				lines = append(lines, p.bypassHint())
			}
		}
		if p.demoTick == nil && p.amp == nil && p.page == 0 && (!p.hasEffects || p.controls.Bypassed()) {
			lines = append(lines, "No NAM needed for dry play", "Add your first NAM (README)")
		}
		if p.canCompareTone() {
			lines = append(lines, "z Tone A/B · Loaded vs edited", "Switch muted · Esc returns to edits")
		}
		if p.page == 0 {
			trim, cab := p.soundStatus()
			if trim != "" {
				lines = append(lines, trim)
			}
			if cab != "" {
				lines = append(lines, cab)
			}
		}
		lines = append(lines, "Ctrl+Z Undo  Ctrl+Y Redo", "Live gain > +1 dB: repeat in 2s")
	}
	// Match entire shortcuts before wrapping so a line break cannot hide a result.
	if f := p.helpSearch; f != nil && f.query != "" {
		matches := lines[:0]
		query := strings.ToLower(f.query)
		for _, row := range lines {
			if strings.Contains(strings.ToLower(row), query) {
				matches = append(matches, row)
			}
		}
		lines = matches
		if len(lines) == 0 {
			lines = []string{"No matching shortcuts"}
		}
	}
	return strings.Split(ansi.Wrap(strings.Join(lines, "\n"), w, ""), "\n")
}

func (p panel) chainPedalSelected() bool {
	stages := p.mixStages()
	row := p.stageMix.row
	return row >= 0 && row < len(stages) && switchKind(p.switchBlocks()[stages[row].index]) == pedalSwitch
}

func (p panel) hasNextAI() bool {
	if !p.canEditAmp() || p.amp.AI == nil {
		return false
	}
	ai := p.amp.AI
	if ai.Slot < 0 || ai.Slot >= len(ai.Presets) {
		return false
	}
	for i, candidate := range ai.Presets {
		if i != ai.Slot && candidate.Rig != nil {
			return true
		}
	}
	return false
}

func (p panel) ampHelp() []string {
	var lines []string
	demo := p.demoTick != nil
	if p.hasKnobs() {
		lines = append(lines, "1–4 Knobs  ←→ 1 dB  0 Reset", "1 then Enter toggles Gate")
	}
	if !p.controls.Bypassed() && len(p.mixStages()) > 0 {
		if !p.stageMix.active {
			if p.knob == 0 {
				lines = append(lines, "Enter Chain  x Mix")
			} else {
				lines = append(lines, "↑ then Enter Chain  x Mix")
			}
		}
		lines = append(lines, p.stageSummary(), "5–7 Toggle listed stages")
	}
	if demo {
		lines = append(lines, "o Tones · Demo NAM or Rig", "Demo saves last this session only")
	} else if p.amp != nil {
		lines = append(lines, "o Tones · No Rig needed")
		if p.watchAI() {
			lines = append(lines, "Shift+A AI  [ Older  ] Newer", "↑↓ Select  Enter Load muted  F5 Scan")
			if p.hasNextAI() {
				lines = append(lines, "w Next AI · Loaded set only")
			}
		}
	}
	if demo && !p.demoNoAmp || p.canChoosePedal() {
		lines = append(lines, "p Pedal · 1 Add PRE  2 Add POST", "Pedal picker · Tab Target  [ ] Move")
	}
	if p.canSwapAmp() {
		lines = append(lines, "n Amp · Add or replace amp NAM")
	}
	if demo || p.canChooseCab() {
		lines = append(lines, "c Cab IR · Load or remove muted")
	}
	if p.canSaveRig() {
		if p.hasSavedRig() {
			lines = append(lines, "s Overwrite  S Save As")
		} else {
			lines = append(lines, "s Save Rig · Mutes before naming")
		}
	}
	return lines
}

// Reserve transport, recording and clip information before paging the body.
func (p panel) helpPage(w int, state, key string) ([]string, int) {
	header := p.helpHeader(w, state)
	body := p.helpBody(w)
	n := max(1, p.height-len(header)-1)
	last := max(0, len(body)-n)
	top := scrollTop(key, min(p.helpTop, last), n, last)
	end := min(top+n, len(body))
	if len(body) < n {
		header = append(header, section("SHORTCUTS", w))
	}
	lines := append(header, body[top:end]...)
	footer := fmt.Sprintf("↑↓ PgUp/PgDn Home/End  %d–%d/%d", top+1, end, len(body))
	if p.helpSearch != nil {
		footer = fmt.Sprintf("↑↓ Scroll  Esc Back  %d–%d/%d", top+1, end, len(body))
	}
	return append(lines, footer), top
}

func (p panel) helpLines(w int, state string) []string {
	lines, _ := p.helpPage(w, state, "")
	return lines
}
