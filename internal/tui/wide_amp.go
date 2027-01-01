package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// Leave six rows at the bottom for the two gain/meter pairs and clip advice.
// A recording, a reset confirmation or a long error displaces decoration first.
func (p panel) wideAmp(w int, header, footer, model, reason, detail string, required []string) []string {
	right := min(32, 28+(w-wideBody)/4)
	left := w - right - 3
	height := min(28, p.height-4)
	if p.display.densityName() == "roomy" {
		height = min(32, p.height-4)
	}
	for _, line := range []string{reason, detail} {
		if line != "" {
			required = append(required, line)
		}
	}
	if p.saveNotice == "" && !p.take.Busy() && !p.stageMix.active {
		if trial := p.aiTrial(); trial != "" {
			required = append(required, trial)
		}
	}
	var rhythm []string
	if p.latest != nil {
		rhythm = p.clickLines(left)
	}
	// Give notices the full width when necessary, e.g. for a saved path.
	var full []string
	var alerts []string
	for _, row := range required {
		if ansi.StringWidth(row) > left {
			full = append(full, row)
		} else {
			alerts = append(alerts, row)
		}
	}
	height -= len(full)
	room := height - 6 - len(rhythm) - len(alerts)
	var sound []string
	if model != "" {
		sound = append(sound, strong.Render(ansi.Truncate(model, left, "…")))
	}
	trim, cab := p.soundStatus()
	sound = append(sound, packKeys(left, p.rigMatchLabel(), trim, cab)...)
	if p.canPerform() {
		if song := p.songStatus(); song != "" {
			sound = append(sound, song)
		}
	}
	if p.stageMix.active {
		sound = append(sound, p.wideStages(left, room-len(sound))...)
	} else {
		sound = append(sound, p.wideSound(left, room-len(sound))...)
	}
	// Keep the rhythm and levels stationary as the sound information changes.
	if len(sound) < room && len(rhythm) > 0 {
		rhythm = append([]string{section("RHYTHM", left)}, rhythm...)
		room--
	}
	body := append(sound, make([]string, max(0, room-len(sound)))...)
	body = append(body, rhythm...)
	body = append(body, alerts...)
	gain := p.knob == 0 && !p.stageMix.active
	body = append(body, p.levelRows(left, gain)...)
	lines := append([]string{header}, full...)
	lines = append(lines, joinPanes(body, p.wideKeys(right, height), left, right)...)
	return append(lines, strong.Render(footer))
}

func (p panel) wideSound(w, room int) []string {
	if !p.hasEffects && p.demoTick == nil {
		guide := []string{section("GET STARTED   ·   DRY", w)}
		if hint := p.dryGuide(); hint != "" {
			if p.held.Input == 0 {
				hint = "Play softly   ·   " + hint
			}
			guide = append(guide, hint)
		}
		if p.canSearchTones() {
			guide = append(guide, "o Tones   ·   Ctrl+F Search Tones")
		}
		if p.amp == nil || p.amp.Disabled == "" && p.amp.Dir == "" {
			guide = append(guide, "Set model_dir to your local NAM folder")
		}
		if p.canChooseCab() {
			guide = append(guide, "c Choose Cab IR")
		}
		guide = append(guide, "Ctrl+K Commands   ·   ? Help")
		return p.hints(guide)[:min(len(guide), max(0, room))]
	}
	var knobs []string
	if p.hasKnobs() {
		knobs = p.knobStrip(w, room >= 12)
		if room > len(knobs)+6 {
			knobs = append([]string{panelSection(p.knobHeading()+"   ·   Gate "+on(p.knobs().enabled), w, p.knob != 0)}, knobs...)
		}
	}
	n := room - len(knobs)
	var lines []string
	if n >= 4 {
		lines = p.signalRack(w, min(n, 6))
		if len(lines) > 0 && lines[0] == "" {
			lines = lines[1:]
		}
	}
	if p.controls.Bypassed() && p.hasEffects && n > len(lines) {
		var names []string
		for _, block := range p.switchBlocks() {
			names = append(names, cleanLabel(filepath.Base(block.File)))
		}
		lines = append(lines, border.Render("Bypassed · "+p.bypassHint()+"   "+strings.Join(names, "  ")))
	}
	if !p.controls.Bypassed() && n > len(lines) {
		if stages := p.stageSummary(); stages != "" && (len(lines) < 5 || strings.Contains(stages, "/")) {
			lines = append(lines, accent.Render(stages))
		}
	}
	lines = append(lines, knobs...)
	if p.hasFXSource() && !p.controls.Bypassed() && len(lines) < room {
		path := p.fxPath()
		if ansi.StringWidth(path) > w {
			path = strings.ReplaceAll(path, " → ", "→")
		}
		if ansi.StringWidth(path) > w {
			path = fxLights(p.stageSettings().FX)
		}
		lines = append(lines, path)
	}
	return lines
}

func (p panel) wideStages(w, room int) []string {
	var lines []string
	if p.stageMix.chain && room >= 8 {
		lines = p.signalRack(w, 5)
	}
	stages := p.mixStages()
	i := stages[p.stageMix.row].index
	stage := p.switchBlocks()[i]
	axis := "←→ Adjust"
	if p.stageMix.chain {
		axis = "↑↓ Adjust"
	}
	lines = append(lines, panelSection(fmt.Sprintf("%d %s  ·  %s  ·  %s", i+1, switchNames[stages[p.stageMix.row].kind], stageFields[p.stageMix.field], axis), w, true))
	lines = append(lines, p.stageMixLines(w, room-len(lines))...)
	if len(lines) < room && stage.File != "" {
		lines = append(lines, cleanLabel(filepath.Base(stage.File)))
	}
	if len(lines) < room && p.baseline != nil && !p.chainChanged && p.demoTick == nil {
		b := p.baseline.edit.Blocks[i]
		lines = append(lines, fmt.Sprintf("Baseline   %s   IN %+d dB   OUT %+d dB   MIX %.0f%%", on(!b.Bypass), b.InDB, b.OutDB, b.Mix*100))
	}
	if len(lines) < room && p.stageMix.chain && p.demoTick == nil {
		lines = append(lines, "Changing the chain mutes audio")
	}
	return lines
}

func (p panel) wideKeys(w, height int) []string {
	var keys []string
	keys = append(keys, panelSection(p.keysHeading(), w, true))
	switch {
	case p.stageMix.chain:
		keys = append(keys, "←→ Stage   ↑↓ Adjust", "Tab Field   0 Reset")
		if p.take.Busy() {
			keys = append(keys, "Space On/Off  Esc Done", border.Render("Locked · Move/Remove/Load"))
		} else {
			keys = append(keys, "Space On/Off   Del Remove", "Enter Replace   Esc Done")
		}
		if !p.take.Busy() && p.chainPedalSelected() {
			keys = append(keys, "[ ] Move pedal")
		}
	case p.stageMix.active:
		keys = append(keys, "↑↓ Stage   ←→ Adjust", "Tab Field   0 Reset", "Enter Done   x / Esc Done")
	case p.knob != 0:
		keys = append(keys, "←→ 1 dB   0 Reset", "↑↓ Gains   Esc Done")
		if p.knob == gainKnob {
			keys = append(keys, p.gainHint(), "a Gain A/B")
		}
		if p.knob == 1 {
			keys = append(keys, "Enter Gate "+on(!p.knobs().enabled))
		}
	default:
		keys = append(keys, "↑↓ / Tab   Select gain", "←→         Adjust 1 dB", "0          Reset to 0 dB")
		if p.hasGainMemory() {
			keys = append(keys, "a          Gain A/B")
		}
	}
	var sound []string
	if p.amp != nil && p.amp.Disabled != "" {
		sound = append(sound, p.tonesLabel())
	} else if p.hasTones() {
		sound = append(sound, "o Tones")
	}
	if p.canChoosePedal() || p.demoTick != nil && !p.demoNoAmp {
		sound = append(sound, "p Pedal")
	}
	if p.canSwapAmp() {
		sound = append(sound, "n Amp")
	}
	if p.canChooseCab() || p.demoTick != nil {
		sound = append(sound, "c Cab IR")
	}
	if p.hasKnobs() {
		if !p.stageMix.active && len(p.mixStages()) > 0 {
			if p.knob == 0 {
				sound = append(sound, "Enter Chain")
			}
			sound = append(sound, "x Mix")
		}
		sound = append(sound, p.knobHint())
		if i, _ := p.gainStage(); i >= 0 {
			sound = append(sound, "Shift+P PRES   Shift+R RES")
		}
		if p.knob != 1 {
			sound = append(sound, "1→Enter Gate on/off")
		}
	}
	if p.hasEffects {
		sound = append(sound, p.bypassAction())
	}
	if p.canCompareTone() && p.ampUnsaved() && !p.take.Busy() && !p.controls.Bypassed() {
		sound = append(sound, "z Tone A/B · mutes")
	}
	if p.hasNextAI() && !p.take.Busy() {
		sound = append(sound, "w Next AI")
	}
	if len(p.edits.undo) > 0 {
		sound = append(sound, "Ctrl+Z Undo")
	}
	if len(p.edits.redo) > 0 {
		sound = append(sound, "Ctrl+Y Redo")
	}
	session := p.sessionActions()
	if p.canOpenRigSlots() {
		session = append(session, "F11 Rig slots")
	}
	if p.canSaveRig() && !p.take.Busy() {
		if p.hasSavedRig() {
			session = append(session, "s Overwrite  Shift+S Save As")
		} else {
			session = append(session, "s Save Rig")
		}
	}
	if p.browser != nil {
		session = append(session, p.stopsREC("i Library · mutes"))
		if !p.muted && p.browser.session.Evaluate != nil {
			session = append(session, p.stopsREC("g Live Library"))
		}
	}
	if len(session) > 5 {
		session = packKeys(w, session...)
	}
	if p.canRecord() && !p.take.Busy() {
		if p.muted {
			session = append(session, section("AFTER UNMUTE", w))
		}
		session = append(session, packKeys(w, "v Record", "Shift+V DI (30s)", "Alt+V Mix+DI (30s)")...)
	}

	if p.take.Active || p.take.Preparing {
		session = append([]string{focus.Render("v Stop recording")}, session...)
	} else if p.take.Saving {
		session = append([]string{"Saving recording…"}, session...)
	}
	if len(session) > 0 {
		session = append([]string{section("SESSION", w)}, session...)
	}
	// Keep transport stationary. Library also needs room for the slot controls.
	reserved := 9
	if p.browser != nil {
		reserved = 10
	}
	start := height - reserved
	var changes saveChanges
	if !p.display.hideChanges && p.height >= 32 && p.baseline != nil && p.baseline.rig != nil {
		changes = p.saveChanges()
	}
	if len(changes) > 0 {
		start -= 4
	}
	keys = p.hints(keys)
	if p.display.hideKeys {
		sound = nil
	} else {
		sound = p.hints(sound)
	}
	if len(sound) > 0 {
		keys = append(keys, section("SOUND", w))
		if len(keys)+len(sound) > start {
			sound = packKeys(w, sound...)
		}
		keys = append(keys, sound...)
	}
	if len(keys) < start {
		keys = append(keys, "Ctrl+G Settings")
	}
	if len(keys) > start {
		keys = keys[:max(0, start)]
	}
	if len(changes) > 0 {
		keys = append(keys, make([]string, max(0, start-len(keys)))...)
		heading := fmt.Sprintf("CHANGES · %d", len(changes))
		if len(changes) > 3 {
			heading += fmt.Sprintf("  +%d more", len(changes)-3)
		}
		keys = append(keys, section(heading, w))
		for _, change := range changes[:min(3, len(changes))] {
			keys = append(keys, strings.Join(strings.Fields(change), " "))
		}
	}
	keys = append(keys, make([]string, max(0, height-reserved-len(keys)))...)
	return append(keys, session...)
}

func (p panel) levelRows(w int, gain bool) []string {
	label := "LEVELS"
	if p.hasGainMemory() {
		label += "   " + p.gainMemory() + "   a Switch A/B"
	}
	hint := p.levelAdvice()
	if w >= 64 && !p.display.simple {
		// Align dB marks to the meter cells below the two gain controls.
		n := meterCells(w)
		marks := []byte(strings.Repeat(" ", n))
		for _, db := range []int{-60, -36, -24, -12, -6, 0} {
			if n < 36 && (db == -6 || db == -36) {
				continue
			}
			v := fmt.Sprint(db)
			start := max(0, (n-1)*(db+60)/60-len(v)+1)
			copy(marks[start:], v)
		}
		label = "LEVELS"
		if p.hasGainMemory() {
			label += " " + p.gainMemory() + "  a A/B"
		}
		offset := 25
		if gain {
			offset -= 2
		}
		label = fmt.Sprintf("%-*s%s dBFS", offset, label, marks)
	}

	return []string{panelSection(label, w, gain),
		p.ampGainRow("INPUT", p.input, p.otherInput, !p.outputSelected && gain, w),
		p.meterRow("PRE", p.current.Input, p.held.Input, w),
		p.ampGainRow("OUTPUT", p.output, p.otherOutput, p.outputSelected && gain, w),
		p.meterRow("POST", p.current.Output, p.held.Output, w), hint}
}
