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
	case p.playingView():
		return "Play"
	case p.stageMix.chain:
		return "Chain"
	case p.stageMix.active:
		return "Mix"
	case p.page >= delayPage && p.fxView == fxPedalboard:
		return "Pedalboard"
	case p.page >= delayPage:
		return fmt.Sprintf("%s %d/%d", p.pageName(), p.page-delayPage+1, len(fxNames))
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
		keys = append(keys, p.stopsREC("i Open Library (muted)"))
		if !p.muted && p.browser.session.Evaluate != nil {
			keys = append(keys, p.stopsREC("g Open Live Library"))
		}
	}
	return keys
}

func (p panel) stopsREC(action string) string {
	if p.take.Active || p.take.Preparing {
		return action + " stops REC"
	}
	return action
}

func (p panel) sessionActions() []string {
	var keys []string
	if p.latest != nil {
		keys = append(keys, p.stopsREC("t Tuner"))
	}
	if p.rig != nil && p.page == 0 {
		keys = append(keys, p.stopsREC("e Edit"))
	}
	if p.page == 0 && p.canEditFX() {
		keys = append(keys, p.stopsREC("F5 FX"))
	}
	if p.canPractice() && !p.take.Busy() {
		keys = append(keys, "Ctrl+P Practice")
	}
	if p.canPerform() {
		if p.take.Busy() {
			keys = append(keys, "F7–9 Scenes")
		} else {
			keys = append(keys, "F6 Show  F7–9 Scenes")
		}
	}
	return keys
}

func (p panel) playActions() []string {
	keys := p.sessionActions()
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
	if !p.tuning() {
		lines = append(lines, p.recordingLines(w)...)
	}
	return p.appendWarning(lines)
}

func (p panel) helpBody(w int) []string {
	var lines []string
	switch {
	case p.fxView == fxPedalboard && p.page >= delayPage && !p.tuning():
		lines = append(lines, "1 Delay  2 Compressor  3 Chorus", "4 Drive  5 Tremolo", "Arrows / Tab / F5 Select pedal", "Space On/Off  Enter Edit", "f Presets (muted) → p Preview", "Ctrl+Z Undo  Ctrl+Y Redo", "u Unmute  r Clear peaks", "Esc Back  F1 Go to")
		if p.hasEffects {
			lines = append(lines, "b Bypass")
		}
	case p.comparison != nil:
		if p.comparison.bracket != nil {
			if p.comparison.Revealed {
				return []string{"Equal place = same round exit", "[n] = Rig number in command", "Esc Quit"}
			}
			lines = append(lines, "Hear A and B, f Pick winner", "y Advance and save to profile", "Space Advance only  n Cancel", "Names appear after the final")
		} else if p.comparison.Blind && !p.comparison.Revealed {
			lines = append(lines, "Enter Reveal A/B identities")
			if p.comparison.Loudness {
				lines = append(lines, "f Prefer current before reveal", "Listen to both, y Save to profile", "n Cancel  Enter Reveal without vote")
			}
		}
		play := "c Switch A/B  u Play from start"
		if p.comparison.singleRig() {
			play = "u Start loop from beginning"
		}
		lines = append(lines, "Esc Quit", play, "←→ Output  0 Reset  r Clear peaks", "Live gain increase: 0 twice in 2s")
	case p.tuning():
		if p.helpSearch == nil {
			lines = append(lines, p.recordingDetails()...)
		}
		lines = append(lines, "Esc Back / t Back  u Unmute dry", "F6 Guide / Next set  0 Chromatic",
			"1–6 Lock string in current set", "Tab Next unchecked string", "a Auto step after OK and quiet", "Backspace Clear string progress", "d S6 D2 only · keeps current set",
			"F7/F8 A4 −/+  F9 440 Hz", "r Clear peaks",
			"z Mute on entry "+p.silentLabel(), "l Auto / compact  s Save settings",
			"Muted still listens to input", "◆ OK after 160 ms within ±3 cents")
	default:
		// Describe the panel after Help closes, using the same availability
		// checks as the key handlers. Only this view's copy changes.
		p.help = false
		if p.helpSearch == nil && p.take.Pair && !p.take.Busy() {
			lines = append(lines, p.recordingDetails()...)
		}
		switch {
		case p.page >= delayPage:
			lines = append(lines, "1 Delay  2 Compressor  3 Chorus", "4 Drive  5 Tremolo", "F5 Next FX  Shift+F5 Previous FX", "Space On/Off  Esc Back to Amp", "↑↓ / Tab Select  ←→ Change", "0 Default (numeric, muted)", "w Graph → A/B diff → Edit", "a FX A/B   x Copy to other side", "* Changed from recalled preset", "f Presets · mute to save or recall", "Ctrl+Z Undo overwrite/delete in User", "Shift+B Pedalboard  Enter Edit", "p Preview inside presets")
			if p.page == delayPage {
				lines = append(lines, "T Tap delay · Sync taps Rhythm BPM", "1/8. = dotted eighth")
			}
			if p.latest != nil {
				lines = append(lines, "Esc → F10 Rhythm · Sync tempo")
			}
		case p.page != 0:
			lines = append(lines, "e Next  Esc Back to Amp  j/l Stage", "↑↓ / Tab Select  ←→ Change")
		case p.stageMix.chain:
			lines = append(lines, "←→ Stage  Tab Field  ↑↓ Adjust", "Space On/Off  Enter Replace", "Del Remove  0 Reset  Esc Done", "Live gain increase: 0 twice in 2s")
			if p.chainPedalSelected() {
				lines = append(lines, "[ ] Move pedal")
			}
		case p.stageMix.active:
			lines = append(lines, "↑↓ Stage  Tab Field  ←→ Adjust", p.hint("0 Reset  x / Enter / Esc Done"), "Live gain increase: 0 twice in 2s")
		case p.knob != 0:
			lines = append(lines, "←→ 1 dB  0 Reset  ↑↓ Gains  Esc Done")
		default:
			lines = append(lines, "↑↓ / Tab Select  ←→ 1 dB  0 → 0 dB", "Live gain increase: 0 twice in 2s")
			if p.playingView() {
				lines = append(lines, "F12 Amp · Esc Back")
			} else {
				lines = append(lines, "F12 Play view · Esc Back")
			}
		}
		if p.page == 0 && p.canToneDown() && !p.controls.Bypassed() {
			lines = append(lines, p.hint("j Tone Down · Half → Full → Off"), "Half step: E → E♭   Full step: E → D", "All strings shift together")
		}
		compactBeat := p.height <= 12 && p.page == 0 && !p.stageMix.active && p.latest != nil && !p.canToneDown() && !p.controls.Bypassed()
		beat := []string{"u Unmute then k Click / d Drums", "[ Slower   ] Faster  (40–240 BPM)", ", Quieter  . Louder  (1 dB)", "Tempo and volumes auto-save on exit"}
		if compactBeat {
			lines = append(lines, beat...)
		}
		if p.demoTick == nil && p.amp == nil && p.page == 0 && (!p.hasEffects || p.controls.Bypassed()) {
			lines = append(lines, "No NAM needed for dry play", "Add your first NAM (README)")
		}
		if p.hasEffects {
			lines = append(lines, p.bypassAction())
		}
		if p.hasGainMemory() && p.page == 0 {
			lines = append(lines, "a Switch gain A/B", "Switch INPUT, OUTPUT, GAIN and trim.", "Rigs save both slots and selection.")
		}
		lines = append(lines, "Ctrl+Z Undo  Ctrl+Y Redo", "Live gain > +1 dB: repeat in 2s")
		if p.page == 0 {
			if sound := p.ampHelp(); len(sound) > 0 {
				lines = append(lines, "─ SOUND")
				lines = append(lines, sound...)
			}
		}
		if p.canSwitchLiveFX() {
			lines = append(lines, "Alt+1 Delay  Alt+2 Compressor", "Alt+3 Chorus  Alt+4 Drive", "Alt+5 Tremolo  Shift+T Tap delay", "Live FX keys keep REC running")
		}
		if p.canCompareTone() && !p.take.Busy() && !p.controls.Bypassed() && p.ampUnsaved() {
			lines = append(lines, "z Tone A/B · Loaded vs edited", "Switch muted · Esc returns to edits")
		}
		lines = append(lines, "─ SESSION", "u Unmute  r Clear peaks")
		if p.canRecord() && !p.take.Busy() {
			when := ""
			if p.muted {
				when = " · after unmute"
			}
			lines = append(lines, "v Record"+when, "Shift+V DI (30s)"+when, "Alt+V Mix+DI (30s)"+when)
		}
		if p.take.Busy() {
			lines = append(lines, "Wait for recording save to finish")
		}
		lines = append(lines, p.sessionActions()...)
		if p.stageMix.active && !p.take.Busy() {
			back := p
			back.stageMix = stageMixFocus{}
			if back.canPractice() {
				lines = append(lines, "Esc → Ctrl+P Practice")
			}
			if back.canPerform() {
				lines = append(lines, "Esc → F6 Show / Scenes")
			}
		}
		if p.canPerform() && !p.take.Busy() {
			lines = append(lines, "F6 Setlist / MIDI Learn", "Ctrl+←/→ Previous / next song")
		}
		if p.latest != nil {
			rhythm := "F10 Rhythm"
			if p.page != 0 {
				rhythm = "Esc → F10 Rhythm"
			}
			lines = append(lines, "─ RHYTHM", rhythm+" · Tab Click / Drums", "Shift+D Next drum pattern", "j/l Drum kit in Rhythm")
			if !compactBeat {
				if p.stageMix.chain {
					beat = append(beat[:1], beat[2:]...)
				}
				lines = append(lines, beat...)
			}
			lines = append(lines, "{ } ±10 BPM · Space Tap in Rhythm", "b Meter in Rhythm · Drums 4/4 only")
		}
		lines = append(lines, "= Enter value · mute to type")
		if p.page >= delayPage {
			lines = append(lines, "Alt+←/→ Fine  Shift+←/→ ×5 muted", "Delay time · Shift+←/→ 50 ms muted", "Home / End Min / Max · muted")
		} else {
			lines = append(lines, "Shift+adjust ×5 · muted only", "Ctrl+adjust Fine · when available")
		}
		lines = append(lines, "─ NAVIGATION", "F1 Go to a panel after closing Help")
		if p.page == 0 {
			lines = append(lines, ": Go to · same as F1", "Ctrl+K Commands · mute to type", "Ctrl+G Settings · display and keys")
			if p.practice != nil && p.hasEffects {
				lines = append(lines, "Ctrl+L Learn Gate · mutes")
			}
			if p.canSearchTones() {
				lines = append(lines, "Ctrl+F Search Tones")
			}
			if p.canSaveRig() && !p.take.Busy() {
				lines = append(lines, "Ctrl+S Save Rig · mutes")
			}
		}
		if p.canOpenRigSlots() {
			lines = append(lines, p.hint("o Tones  F11 Recall a Rig slot"))
			if p.playingView() {
				lines = append(lines, "F2/F3/F4 Rig 1/2/3")
			} else {
				lines = append(lines, "F12 Play → F2/F3/F4 Rig 1/2/3")
			}
			if p.browser.session.MIDIDevice != "" {
				if hint := p.midiHint(); hint != "" {
					lines = append(lines, hint)
				} else {
					lines = append(lines, "Play MIDI CC82–84 Rigs 1–3", "85 Drums  86 Click  87 Record")
				}
			}
		}
		lines = append(lines, p.libraryActions()...)
		if p.page == 0 {
			if label := p.rigMatchLabel(); label != "" {
				lines = append(lines, label)
			}
			trim, cab := p.soundStatus()
			if trim != "" {
				lines = append(lines, trim)
			}
			if cab != "" {
				lines = append(lines, cab)
			}
		}
	}
	if p.page == 0 && p.canEditFX() && !p.take.Busy() {
		lines = append(lines, "Shift+B Pedalboard")
	}
	if p.markGap != nil {
		lines = append(lines, gapShortcut)
	}
	if f := p.helpSearch; f != nil && strings.TrimSpace(f.query) != "" {
		var matches []string
		for _, row := range lines {
			if strings.HasPrefix(row, "─ ") {
				continue
			}
			for _, action := range strings.Split(row, "  ") {
				switch action {
				case "F5 FX", "F5 FX stops REC":
					action += " · Delay / Compressor / Chorus / Drive / Tremolo"
				case "v Record", "v Record · after unmute":
					action = strings.Replace(action, "Record", "Record · start recording", 1)
				}
				if helpMatches(action, f.query) {
					matches = append(matches, action)
				}
			}
		}
		// Keep contextual instructions first. Share the palette's field
		// search, aliases and ordered-letter fallback without running a key.
		if p.page == 0 && p.canNavigate() {
			fallback := len(matches) == 0
			for _, item := range p.matchingCommands(f.query) {
				if fallback || item.page != 0 && helpMatches(item.label, f.query) {
					matches = append(matches, "Ctrl+K → "+item.label)
				}
			}
		}
		lines = matches
		if len(lines) == 0 {
			lines = []string{"No matching shortcuts"}
		}
	}
	return strings.Split(ansi.Wrap(strings.Join(lines, "\n"), w, ""), "\n")
}

// Match prefixes of words, including multi-key aliases, before wrapping.
func helpMatches(action, query string) bool {
	if action == gapShortcut {
		action += " dropout"
	}
	words := strings.Fields(strings.ToLower(strings.ReplaceAll(action, "A/B", "A/B AB")))
	for _, token := range strings.Fields(strings.ToLower(query)) {
		found := false
		for _, word := range words {
			if strings.HasPrefix(word, token) && (token != "di" || word == "di") {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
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
	if p.hasKnobs() && !p.stageMix.active {
		if i, _ := p.gainStage(); i >= 0 {
			lines = append(lines, "2 GAIN · ±12 dB · 2 Next amp", "Enter Level trim · a Gain A/B", "Shift+P Presence · Shift+R Resonance", "±6 dB · Repeat key for next amp")
		}
		lines = append(lines, p.knobHint()+"  ←→ 1 dB  0 Reset", "1 then Enter toggles Gate", "EQ · 3 Bass / 4 Middle / 5 Treble")
	}
	if !p.controls.Bypassed() && len(p.mixStages()) > 0 {
		if !p.stageMix.active {
			if p.knob == 0 {
				lines = append(lines, p.hint("Enter Chain  x Mix"))
			} else {
				lines = append(lines, p.hint("↑ then Enter Chain  x Mix"))
			}
		}
		lines = append(lines, p.stageSummary(), "6–8 Toggle or pick a stage")
	}
	if demo {
		lines = append(lines, p.hint("o Tones · Demo NAM or Rig"), "Demo saves last this session only")
	} else if p.amp != nil && p.amp.Disabled != "" {
		lines = append(lines, p.tonesLabel())
	} else if p.amp != nil {
		lines = append(lines, p.hint("o Tones · No Rig needed"))
		if p.watchAI() {
			lines = append(lines, "Shift+A AI  [ Older  ] Newer", "↑↓ Select  Enter Load muted  AI: F5 Scan")
			if p.hasNextAI() && !p.take.Busy() {
				lines = append(lines, "w Next AI · Loaded set only")
			}
		}
	}
	if p.canSwapAmp() {
		lines = append(lines, p.hint("n Amp · Add or replace amp NAM"))
	}
	for _, item := range p.ampShortcuts() {
		switch item.key {
		case "p":
			lines = append(lines, item.label+" · 1 Add PRE  2 Add POST", "Pedal picker · Tab Target  [ ] Move")
		case "c":
			lines = append(lines, item.label+" · Load or remove muted")
		default:
			lines = append(lines, item.label)
		}
	}
	if p.canSaveRig() && !p.take.Busy() {
		if p.hasSavedRig() {
			lines = append(lines, "s Overwrite  Shift+S Save As · mutes")
		} else {
			lines = append(lines, "s Save Rig · Mutes before naming")
		}
	}
	return lines
}

// Reserve transport, recording and clip information before paging the body.
func (p panel) helpPage(w int, state, key string) ([]string, int) {
	header := p.helpHeader(w, state)
	n := max(1, p.height-len(header)-1)
	width := w
	if w >= wideBody {
		width = (w - 3) / 2
	}
	body := p.helpBody(width)
	page := n
	if width < w {
		page *= 2
	}
	last := max(0, len(body)-page)
	// A category jump may put the final short section at the top. Keep it
	// there on redraw, even when all of the remaining rows fit on one page.
	top := min(p.helpTop, len(body)-1)
	if key != "" && key != "left" && key != "right" {
		top = scrollTop(key, top, page, max(top, last))
		if key == "end" {
			top = last
		}
	}
	if key == "left" || key == "right" {
		step := 1
		if key == "left" {
			step = -1
		}
		for i := top + step; i >= 0 && i < len(body); i += step {
			if i == 0 || strings.HasPrefix(body[i], "─ ") {
				top = i
				break
			}
		}
	}
	end := min(top+page, len(body))
	if len(body) < n {
		header = append(header, section("SHORTCUTS", w))
	}
	lines := header
	if end-top > n {
		lines = append(lines, joinPanes(body[top:top+n], body[top+n:end], width, w-width-3)...)
	} else {
		lines = append(lines, body[top:end]...)
	}
	footer := fmt.Sprintf("↑↓ PgUp/PgDn Home/End  %d–%d/%d", top+1, end, len(body))
	if w >= 54 && p.comparison == nil && !p.tuning() {
		footer = "←→ Category  " + footer
	}
	if p.helpSearch != nil {
		footer = fmt.Sprintf("↑↓ Scroll  Esc Back  %d–%d/%d", top+1, end, len(body))
	}
	return append(lines, footer), top
}

func (p panel) helpLines(w int, state string) []string {
	lines, _ := p.helpPage(w, state, "")
	return lines
}
