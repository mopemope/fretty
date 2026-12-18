package tui

import "fmt"

// Keep destinations in fixed positions even if availability changes.
const (
	menuTuner   = len(pageNames)
	menuLibrary = menuTuner + 1
)

func (p panel) canNavigate() bool {
	return !p.help && p.canHelp() && !p.tuning() && p.comparison == nil
}

func (p panel) destination(index int) (label string, enabled bool) {
	switch index {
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
		p.menuIndex = max(0, p.menuIndex-1)
	case "down":
		p.menuIndex = min(menuLibrary, p.menuIndex+1)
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
	lines := []string{fmt.Sprintf("Go to  %d/%d  %s  m Mute", p.menuIndex+1, menuLibrary+1, state)}
	lines = append(lines, p.recordingLines(w)...)
	if hint := p.clipHint(); hint != "" {
		lines = append(lines, "CLIP "+hint)
	}
	count := min(menuLibrary+1, p.height-len(lines)-1)
	first := max(0, p.menuIndex-count+1)
	for i := first; i < first+count; i++ {
		name, _ := p.destination(i)
		mark := "  "
		if i == p.menuIndex {
			mark = "› "
		}
		lines = append(lines, mark+name)
	}
	return append(lines, "↑↓ Select  Enter Go  Esc Close")
}
