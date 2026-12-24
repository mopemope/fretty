package tui

import (
	"fmt"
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
	label       string
	menu        *menuChoice
	page, field int
	key         string
}

func (p panel) commands() []commandItem {
	var result []commandItem
	add := func(item commandItem) {
		// Recording completion must not change matches or shift the selected command.
		if helpMatches(strings.TrimSuffix(item.label, waitForSave), p.palette.query) {
			result = append(result, item)
		}
	}
	for _, item := range p.menuChoices() {
		// Keep the searchable F12 Amp entry when both destinations lead to Amp.
		if item.id == 0 && p.playingView() {
			continue
		}
		if item.id == menuFX || item.id == menuNAM && p.amp != nil && p.amp.Disabled != "" {
			continue
		}
		if item.blocked && item.key == "" {
			continue
		}
		add(commandItem{label: item.label, menu: &item})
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
	if p.hasKnobs() {
		for i, name := range knobNames {
			add(commandItem{label: fmt.Sprintf("%s · %d", name, i+1), key: fmt.Sprint(i + 1)})
		}
	}
	if p.canEditFX() {
		fx := p.controls.Settings().FX
		for i, name := range fxNames {
			e := editor{page: delayPage + i}
			for j := range e.fieldCount() {
				e.field = j
				field, _, _ := strings.Cut(e.fxParameter(&fx, 0), "  ")
				if j == 0 {
					field = "On/Off"
				}
				add(commandItem{label: "FX · " + name + " " + field, page: e.page, field: j})
			}
		}
	}
	add(commandItem{label: "Theme · " + p.display.themeName() + " · cycle", key: "theme"})
	add(commandItem{label: "Density · " + p.display.densityName() + " · cycle", key: "density"})
	return result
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
		if (item.key == "s" || item.key == "S") && p.take.Busy() || item.menu != nil && item.menu.blocked {
			return p, nil
		}
		p.palette = nil
		switch {
		case item.menu != nil:
			p.menuOpen, p.menuIndex = true, item.menu.id
			return p.Update(msg)
		case item.page != 0:
			p.knob = 0
			p.goPage(item.page)
			p.field = item.field
		case item.key == "ctrl+f":
			return p.searchTones()
		case item.key == "theme":
			p.display.theme = (p.display.theme + 1) % len(themes)
		case item.key == "density":
			p.display.density = (p.display.density + 1) % len(densities)
		default:
			return p.Update(tea.KeyPressMsg{Code: rune(item.key[0]), Text: item.key})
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
	if clip := p.clipHint(); clip != "" {
		lines = append(lines, "CLIP "+clip)
	}
	if !p.muted {
		return append(lines, p.stopsREC("m Mute to type"), "Esc Cancel")
	}
	lines = append(lines, "Find "+c.input.view(c.query, w-5))
	items := p.commands()
	if len(items) == 0 {
		return append(lines, "No matching commands", "Esc Cancel")
	}
	n := min(len(items), p.height-len(lines)-1)
	row := min(c.row, len(items)-1)
	first := min(max(0, row-n/2), len(items)-n)
	for i := first; i < first+n; i++ {
		label := ansi.Truncate(items[i].label, w-2, "…")
		if i == row {
			lines = append(lines, focus.Render("› "+label))
		} else {
			lines = append(lines, "  "+label)
		}
	}
	return append(lines, fmt.Sprintf("↑↓ Pick  Enter Open  Esc Back  %d/%d", row+1, len(items)))
}
