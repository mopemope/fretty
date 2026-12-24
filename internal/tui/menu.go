package tui

import "fmt"

// Keep destinations in fixed positions even if availability changes.
const (
	menuNAM     = -1
	menuTuner   = len(pageNames)
	menuLibrary = menuTuner + 1
)

func (p panel) hasTones() bool {
	return p.demoTick != nil || p.amp != nil || p.browser != nil && p.browser.original.Rig != nil && !p.browser.session.Offline
}

func (p panel) lastDestination() int {
	if p.demoTick != nil {
		return 0 // Only Tones and Amp are available in the silent demo.
	}
	return menuLibrary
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
		return "Tuner (dry, stops recording)", true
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
	case "up":
		first := 0
		if p.hasTones() {
			first = menuNAM
		}
		p.menuIndex = max(first, p.menuIndex-1)
	case "down":
		p.menuIndex = min(p.lastDestination(), p.menuIndex+1)
	case "esc":
		if !repeat {
			p.menuOpen = false
		}
	case "enter":
		if repeat {
			return
		}
		if _, ok := p.destination(p.menuIndex); !ok {
			return
		}
		p.menuOpen = false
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
	offset := 0
	if p.hasTones() {
		offset = 1
	}
	total := p.lastDestination() + 1 + offset
	lines := []string{fmt.Sprintf("Go to  %d/%d  %s  m Mute", p.menuIndex+1+offset, total, state)}
	lines = append(lines, p.recordingLines(w)...)
	if hint := p.clipHint(); hint != "" {
		lines = append(lines, "CLIP "+hint)
	}
	var note []string
	if p.menuIndex == menuLibrary && p.browser == nil {
		note = []string{"Needs Rig + --library", "Offline: fretty tui --library", "fretty tui --rig PATH --library"}
	}
	if p.demoTick != nil {
		note = []string{"Silent demo · Session only"}
	}
	if p.page == 0 && p.height > len(lines)+total+len(note)+1 {
		quick := "F12 Play"
		if p.playingView() {
			quick = "F12 Amp"
		}
		if p.latest != nil {
			quick = "F10 Rhythm  " + quick
		}
		if p.canEditFX() {
			quick += "  F5 FX"
		}
		note = append(note, quick)
	}
	count := min(total, p.height-len(lines)-1-len(note))
	first := max(-offset, p.menuIndex-count+1)
	for i := first; i < first+count; i++ {
		name, _ := p.destination(i)
		mark := "  "
		if i == p.menuIndex {
			mark = "› "
		}
		lines = append(lines, mark+name)
	}
	lines = append(lines, note...)
	if _, enabled := p.destination(p.menuIndex); !enabled {
		return append(lines, "↑↓ Select  Unavailable  Esc Close")
	}
	return append(lines, "↑↓ Select  Enter Go  Esc Close")
}
