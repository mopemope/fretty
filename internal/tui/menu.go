package tui

import (
	"fmt"
	"slices"
	"strings"
)

// Keep destinations in fixed positions even if availability changes.
const (
	waitForSave = " · wait for save"
	menuNAM     = -1
	menuTuner   = len(pageNames)
	menuLibrary = menuTuner + 1
)

func (p panel) hasTones() bool {
	return p.demoTick != nil || p.amp != nil || p.browser != nil && p.browser.original.Rig != nil && !p.browser.session.Offline
}

func (p panel) tonesLabel() string {
	if p.amp != nil && p.amp.Disabled != "" {
		if strings.Contains(p.amp.Disabled, "--diagnostics") {
			return "Tones locked · Diagnostics"
		}
		return "Tones locked · " + strings.TrimSpace(p.amp.Disabled)
	}
	return "Tones"
}

const (
	menuFX = menuLibrary + 1 + iota
	menuShow
	menuRhythm
	menuSlots
	menuPlay
	menuPractice
)

type menuChoice struct {
	id         int
	label, key string
	blocked    bool
}

// Use stable IDs, even when an optional destination disappears. Check the
// state the direct shortcut will see after the menu closes.
func (p panel) menuChoices() []menuChoice {
	p.menuOpen = false
	var items []menuChoice
	if p.hasTones() {
		items = append(items, menuChoice{id: menuNAM, label: p.tonesLabel()})
	}
	last := menuLibrary
	if p.demoTick != nil {
		last = 0
	}
	for i := 0; i <= last; i++ {
		label, enabled := p.destination(i)
		items = append(items, menuChoice{id: i, label: label, blocked: !enabled})
	}
	if p.page != 0 {
		return items
	}
	add := func(id int, label, key string, wait bool) {
		blocked := wait && p.take.Busy()
		if blocked {
			label += waitForSave
		}
		items = append(items, menuChoice{id, label, key, blocked})
	}
	if p.canEditFX() {
		add(menuFX, p.stopsREC("F5 FX"), "f5", false)
	}
	if p.canPerform() {
		add(menuShow, "F6 Show", "f6", true)
	}
	if p.latest != nil {
		add(menuRhythm, "F10 Rhythm", "f10", false)
	}
	if p.hasRigSlots() {
		add(menuSlots, "F11 Rig slots", "f11", true)
	}
	play := "F12 Play"
	if p.playingView() {
		play = "F12 Amp"
	}
	add(menuPlay, play, "f12", false)
	if p.canPractice() {
		add(menuPractice, "Ctrl+P Practice", "ctrl+p", true)
	}
	return items
}

func (p panel) menuSelection() ([]menuChoice, int) {
	items := p.menuChoices()
	return items, slices.IndexFunc(items, func(c menuChoice) bool { return c.id == p.menuIndex })
}

// Route Enter through the exact same handlers as the direct keys.
func (p *panel) menuShortcut(key string) string {
	if !p.canNavigate() {
		return key
	}
	items, i := p.menuSelection()
	if key == "enter" {
		if i < 0 || items[i].blocked {
			return ""
		}
		if items[i].key == "" {
			return key
		}
		p.menuOpen = false
		return items[i].key
	}
	for _, item := range items {
		if key != "" && key == item.key && !item.blocked {
			p.menuOpen = false
			return key
		}
	}
	return key
}

func (p panel) canNavigate() bool {
	return !p.help && p.canHelp() && !p.tuning() && p.comparison == nil
}

func (p panel) destination(index int) (label string, enabled bool) {
	switch index {
	case menuNAM:
		return "Tones", true
	case 0:
		return "Amp", true
	case menuTuner:
		if p.latest == nil {
			return "Tuner (no real input)", false
		}
		return p.stopsREC("t Tuner (dry)"), true
	case menuLibrary:
		if p.browser == nil || p.browser.original.Rig == nil {
			return "Library (unavailable)", false
		}
		if p.take.Active || p.take.Preparing {
			return "Library (mutes, stops REC)", true
		}
		return "Library (mutes audio)", true
	default:
		label = "Edit: " + pageNames[index]
		if p.rig == nil {
			return label + " (no Rig)", false
		}
		if p.take.Active || p.take.Preparing {
			label += " (stops recording)"
		}
		return label, true
	}
}

func (p *panel) menuKey(key string, repeat bool) {
	if !p.canNavigate() {
		p.menuOpen = false
		return
	}
	switch key {
	case "up", "down", "home", "end":
		items, i := p.menuSelection()
		switch key {
		case "up":
			i--
		case "down":
			i++
		case "home":
			i = 0
		case "end":
			i = len(items) - 1
		}
		p.menuIndex = items[max(0, min(i, len(items)-1))].id
	case "esc":
		if !repeat {
			p.menuOpen = false
		}
	case "enter":
		if repeat || p.menuIndex > menuLibrary || p.menuIndex == menuNAM {
			return
		}
		if _, ok := p.destination(p.menuIndex); !ok {
			return
		}
		p.menuOpen = false
		if p.menuIndex == 0 {
			p.knob = 0
			p.stageMix = stageMixFocus{}
			p.setPlayView(false)
		}
		if p.menuIndex == p.page {
			return
		}
		p.clearSwitchNotice()
		switch p.menuIndex {
		case menuTuner:
			p.switchTuner()
		case menuLibrary:
			p.openLibrary(false)
		default:
			p.goPage(p.menuIndex)
		}
	}
}

func (p panel) menuLines(w int, state string) []string {
	items, index := p.menuSelection()
	total := len(items)
	lines := []string{fmt.Sprintf("Go to  %d/%d  %s  m Mute", index+1, total, state)}
	lines = append(lines, p.recordingLines(w)...)
	lines = p.appendWarning(lines)
	var note []string
	if p.menuIndex == menuLibrary && p.browser == nil {
		note = []string{"Needs Rig + --library", "Offline: fretty tui --library", "fretty tui --rig PATH --library"}
	}
	if p.demoTick != nil {
		note = []string{"Silent demo · Session only"}
	}
	if p.page == 0 && p.canEditFX() && (p.take.Active || p.take.Preparing) && p.height < len(lines)+total+1 {
		note = append([]string{p.stopsREC("F5 FX")}, note...)
	}
	note = note[:min(len(note), max(0, p.height-len(lines)-2))]
	count := min(total, p.height-len(lines)-1-len(note))
	first := max(0, index-count+1)
	for i := first; i < first+count; i++ {
		mark := "  "
		if i == index {
			mark = "› "
		}
		lines = append(lines, mark+items[i].label)
	}
	lines = append(lines, note...)
	if index < 0 || items[index].blocked {
		return append(lines, "↑↓ Select  Unavailable  Esc Close")
	}
	return append(lines, "↑↓ Select  Enter Go  Esc Close")
}
