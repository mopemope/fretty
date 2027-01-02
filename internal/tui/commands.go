package tui

import (
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

type commandPalette struct {
	input fieldInput
	query string
	row   int
}

func (c *commandPalette) edit(msg tea.Msg) {
	c.query = c.input.edit(c.query, msg, 96)
	c.row = 0
}

// A text field already owns the following keys. Other dialogs must
// absorb a rejected search, even when the underlying screen is Amp.
func (p panel) rejectSearch() bool {
	switch {
	case p.confirm != nil || p.gateLearn != nil || p.tone != nil:
		return true
	case p.pendingInput != nil || p.palette != nil || p.number != nil || p.helpSearch != nil:
		return false
	case p.chooser != nil:
		return p.chooser.editing == ""
	case p.practicing():
		return !p.practice.typing
	case p.show != nil:
		return p.show.naming == ""
	case p.settings != nil:
		return !p.settings.capture
	case p.fxMenu != nil:
		return p.fxMenu.input == nil
	case p.browser != nil && p.browser.visible:
		b := p.browser
		if b.helpSearch != nil || b.pack != nil && b.pack.editing {
			return false
		}
		switch b.prompt {
		case "Filter", "Name", "Save As", "Pitch":
			return false
		}
		return true
	default:
		return p.rhythm != nil || p.page != 0 || p.menuOpen || p.rigSlots != nil || !p.canNavigate()
	}
}

func (p panel) canSearchTones() bool {
	return p.demoTick == nil && p.hasTones() && (p.amp == nil || p.amp.Disabled == "")
}

func (p panel) searchTones() (tea.Model, tea.Cmd) {
	cmd := p.openChooser(false)
	// Use the same mute prompt and pending input as o followed by /.
	model, _ := p.chooserKey(tea.KeyPressMsg{Code: '/', Text: "/"})
	return model, cmd
}

type commandItem struct {
	approximate           bool
	label, value, blocked string
	menu                  *menuChoice
	page, field           int
	key                   string
}

// These actions appear in both the Amp help and the command palette.
// Keep the original key for dispatch even when the displayed key changes.
func (p panel) ampShortcuts() []commandItem {
	var items []commandItem
	if p.canSwapAmp() {
		items = append(items, commandItem{label: p.hint("n Amp model"), key: "n"})
	}
	if p.demoTick != nil && !p.demoNoAmp || p.canChoosePedal() {
		items = append(items, commandItem{label: p.hint("p Pedal"), key: "p"})
	}
	if p.demoTick != nil || p.canChooseCab() {
		items = append(items, commandItem{label: p.hint("c Cab IR"), key: "c"})
	}
	if p.canEditFX() {
		items = append(items, commandItem{label: p.stopsREC("F5 → f Presets"), key: "presets"})
	}
	return append(items, commandItem{label: "? Help · / Find", key: "?"})
}

const gapShortcut = "Ctrl+O Mark audible gap"

func (p panel) commands() []commandItem {
	return p.matchingCommands(p.palette.query)
}

func (p panel) matchingCommands(query string) []commandItem {
	var exact, result, alias, fuzzy []commandItem
	term := strings.ToLower(strings.TrimSpace(query))
	aliases := map[string]string{"2": " drive", "chain": " signal path", "mix": " blend", "b": " dry", "j": " pitch transpose", "ctrl+z": " revert", "ctrl+y": " repeat"}
	add := func(item commandItem) {
		// Recording completion must not change matches or shift the selected command.
		label := strings.TrimSuffix(item.label, waitForSave)
		if helpMatches(label, query) {
			if term != "" && strings.Contains(strings.ToLower(label), term) {
				exact = append(exact, item)
			} else {
				result = append(result, item)
			}
		} else if a := aliases[item.key]; a != "" && helpMatches(label+a, query) {
			alias = append(alias, item)
		} else if commandMatch(label, query) {
			item.approximate = true
			fuzzy = append(fuzzy, item)
		}
	}
	for _, item := range p.menuChoices() {
		// Keep the searchable F12 Amp entry when both destinations lead to Amp.
		if item.id == 0 && p.playingView() {
			continue
		}
		if item.id == menuNAM && p.amp != nil && p.amp.Disabled != "" {
			add(commandItem{label: item.label, blocked: "Restart fretty tui"})
			continue
		}
		if item.blocked && item.key == "" {
			continue
		}
		add(commandItem{label: item.label, menu: &item})
	}
	for _, item := range p.ampShortcuts() {
		add(item)
	}
	if p.hasGainMemory() {
		add(commandItem{label: "Gain A/B · a", blocked: "Esc → a on Amp"})
	}
	if p.canEditFX() {
		board := commandItem{label: "Pedalboard · Shift+B", key: "B"}
		if p.take.Busy() {
			board.blocked = "Wait for recording"
		}
		add(board)
		add(commandItem{label: "Tap tempo · Shift+T", blocked: "Use Amp INPUT/OUTPUT"})
	}
	if p.markGap != nil {
		add(commandItem{label: gapShortcut, key: "ctrl+o"})
	}
	if p.canSearchTones() {
		add(commandItem{label: "Search Tones · Ctrl+F", key: "ctrl+f"})
	}
	if p.canSaveRig() {
		wait := ""
		if p.take.Busy() {
			wait = waitForSave
		}
		save := "Save Rig"
		if p.hasSavedRig() {
			save = "Save Rig · Overwrite"
		}
		add(commandItem{label: save + " · Ctrl+S" + wait, key: "s"})
		if p.hasSavedRig() {
			add(commandItem{label: "Save As · Shift+S" + wait, key: "S"})
		}
	}
	if len(p.mixStages()) > 0 && !p.controls.Bypassed() {
		add(commandItem{label: "Chain · Enter", key: "chain"})
		add(commandItem{label: "Stage Mix · " + p.display.bound("x"), key: "mix"})
	}
	if p.canToneDown() && !p.controls.Bypassed() {
		add(commandItem{label: "Tone Down · " + p.display.bound("j"), key: "j", value: fmt.Sprintf("%+d st", p.controls.Settings().Pitch.Semitones)})
	}
	if p.hasEffects {
		add(commandItem{label: "Bypass · " + p.display.bound("b"), key: "b", value: on(p.controls.Bypassed())})
	}
	if p.canRecord() {
		add(commandItem{label: "Record · v / Shift+V DI / Alt+V Mix+DI", blocked: "Esc → u Unmute → v Record"})
	}
	for _, a := range []struct {
		name, key string
		n         int
	}{{"Undo", "ctrl+z", len(p.edits.undo)}, {"Redo", "ctrl+y", len(p.edits.redo)}} {
		item := commandItem{label: a.name + " · " + a.key, key: a.key}
		if a.n == 0 {
			item.blocked = "No edits to " + strings.ToLower(a.name)
		}
		add(item)
	}
	if p.hasKnobs() {
		k := p.knobs()
		for _, key := range p.knobOrder() {
			var db int
			if key == gainKnob || toneKnob(key) {
				i, _ := p.gainStage()
				b := p.stageSettings().Blocks[i]
				field, _ := ampField(&b, key)
				db = *field
			} else {
				db = k.db[knobIndex(key)]
			}
			name, shortcut := knobNames[key-1], knobKeys[key-1]
			if key == gainKnob {
				name = "Amp GAIN"
			}
			if toneKnob(key) {
				shortcut = "Shift+" + shortcut
			}
			add(commandItem{label: name + " · " + shortcut, key: knobKeys[key-1], value: fmt.Sprintf("%+d dB", db)})
		}
	}
	if p.canEditFX() {
		fx := p.stageSettings().FX
		for i, name := range fxNames {
			e := editor{page: delayPage + i}
			for j := range e.fieldCount() {
				e.field = j
				field, value, _ := strings.Cut(e.fxDisplay(fx, p.controls.DelayTempo()), "  ")
				if j == 0 {
					field = "On/Off"
				}
				add(commandItem{label: "FX · " + name + " " + field, page: e.page, field: j, value: value})
			}
			add(commandItem{label: fmt.Sprintf("Alt+%d · Toggle %s", i+1, name), blocked: "Use Amp INPUT/OUTPUT"})
		}
	}
	add(commandItem{label: "Settings · Ctrl+G", key: "settings"})
	add(commandItem{label: "Theme · " + p.display.themeName() + " · cycle", key: "theme"})
	add(commandItem{label: "Density · " + p.display.densityName() + " · cycle", key: "density"})
	result = append(append(exact, result...), alias...)
	if len(result) == 0 {
		if term != "" {
			first := string([]rune(term)[0])
			slices.SortStableFunc(fuzzy, func(a, b commandItem) int {
				score := func(i commandItem) int {
					if strings.HasPrefix(strings.ToLower(i.label), first) {
						return 0
					}
					return 1
				}
				return score(a) - score(b)
			})
		}
		return fuzzy
	}
	if query == "" {
		rank := func(a commandItem) int {
			if i := slices.Index(p.recentCommands[:], strings.TrimSuffix(a.label, waitForSave)); i >= 0 {
				return i
			}
			return len(p.recentCommands)
		}
		slices.SortStableFunc(result, func(a, b commandItem) int { return rank(a) - rank(b) })
	}
	return result
}

// Fall back to ordered letters only when no word-prefix query matched.
func commandMatch(label, q string) bool {
	for _, word := range strings.Fields(strings.ToLower(q)) {
		rest := strings.ToLower(label)
		for _, r := range word {
			_, tail, ok := strings.Cut(rest, string(r))
			if !ok {
				return false
			}
			rest = tail
		}
	}
	return true
}

func (p *panel) rememberCommand(label string) {
	i := slices.Index(p.recentCommands[:], label)
	if i < 0 {
		i = len(p.recentCommands) - 1
	}
	copy(p.recentCommands[1:], p.recentCommands[:i])
	p.recentCommands[0] = label
}

func (p panel) paletteKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c, k := p.palette, shortcut(msg)
	if k == "ctrl+c" {
		p.palette = nil
		return p.requestQuit(true)
	}
	if k == "esc" && !msg.IsRepeat {
		p.palette = nil
		return p, nil
	}
	if !p.muted {
		switch k {
		case "m":
			p.muteFor("Command search")
		case "v":
			if !msg.IsRepeat && (p.take.Active || p.take.Preparing) {
				p.stopRecording()
			}
		}
		return p, nil
	}
	switch k {
	case "up":
		c.row = max(0, c.row-1)
	case "down":
		c.row = max(0, min(c.row+1, len(p.commands())-1))
	case "enter":
		if msg.IsRepeat || !p.canNavigate() {
			return p, nil
		}
		items := p.commands()
		if c.row >= len(items) {
			return p, nil
		}
		item := items[c.row]
		p.refreshRecording()
		if item.blocked != "" || (item.key == "s" || item.key == "S") && p.take.Busy() || item.menu != nil && item.menu.blocked {
			return p, nil
		}
		p.rememberCommand(strings.TrimSuffix(item.label, waitForSave))
		p.palette = nil
		switch {
		case item.menu != nil:
			p.menuOpen, p.menuIndex = true, item.menu.id
			return p.Update(msg)
		case item.page != 0:
			p.knob = 0
			p.goPage(item.page)
			p.field = item.field
		case item.key == "chain" || item.key == "mix":
			p.knob = 0
			p.stageMix = stageMixFocus{active: true, chain: item.key == "chain"}
		case item.key == "ctrl+z" || item.key == "ctrl+y":
			p.applyHistory(item.key)
		case item.key == "ctrl+f":
			return p.searchTones()
		case item.key == "ctrl+o":
			return p.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
		case item.key == "presets":
			p.nextFX(1)
			p.openFXPresets()
		case item.key == "settings":
			p.openSettings()
		case item.key == "theme":
			p.display.theme = (p.display.theme + 1) % len(themes)
		case item.key == "density":
			p.display.density = (p.display.density + 1) % len(densities)
		default:
			k := p.display.bound(item.key)
			return p.Update(tea.KeyPressMsg{Code: rune(k[0]), Text: k})
		}
	default:
		c.edit(msg)
	}
	return p, nil
}

func (p panel) paletteLines(w int, state string) []string {
	c := p.palette
	lines := []string{"COMMANDS  " + state}
	lines = append(lines, p.recordingLines(w)...)
	lines = p.appendWarning(lines)
	if !p.muted {
		return append(lines, p.stopsREC("m Mute to type"), "Esc Cancel")
	}
	lines = append(lines, "Find "+c.input.view(c.query, w-5))
	items := p.commands()
	if len(items) == 0 {
		return append(lines, "No matching commands", "Esc Cancel")
	}
	if items[0].approximate {
		lines[0] += "  Fuzzy"
	}
	n := min(len(items), p.height-len(lines)-1)
	row := min(c.row, len(items)-1)
	first := min(max(0, row-n/2), len(items)-n)
	for i := first; i < first+n; i++ {
		item := items[i]
		label := ansi.Truncate(item.label, w-2, "…")
		if item.value != "" {
			label = ansi.Truncate(label, w-4-ansi.StringWidth(item.value), "…")
			label += strings.Repeat(" ", w-2-ansi.StringWidth(label+item.value)) + item.value
		}
		if item.blocked != "" {
			if item.key == "" && item.menu == nil {
				label = border.Render(label + " · keys")
			} else {
				label = border.Render(label + " · unavailable")
			}
		}
		if i == row {
			lines = append(lines, focus.Render("› "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	if items[row].blocked != "" {
		return append(lines, items[row].blocked+"  Esc Back")
	}
	return append(lines, fmt.Sprintf("↑↓ Pick  Enter Open  Esc Back  %d/%d", row+1, len(items)))
}
