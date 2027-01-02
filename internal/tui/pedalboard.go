package tui

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"
)

// The overview has no editable field. Keep numeric shortcuts and arrows
// from accidentally changing a hidden control.
func (p *panel) pedalboardKey(key string, repeat bool) bool {
	switch key {
	case "q", "ctrl+c", "?", "m", "u", "r", "b", "ctrl+z", "ctrl+y", "f1":
		return false
	}
	if repeat {
		return true
	}
	switch key {
	case "1", "2", "3", "4", "5", "left", "right", "up", "down", "tab", "shift+tab", "f5", "shift+f5":
		switch key {
		case "1", "2", "3", "4", "5":
			p.goPage(delayPage + int(key[0]-'1'))
		case "left", "up", "shift+tab", "shift+f5":
			p.nextFX(-1)
		default:
			p.nextFX(1)
		}
		p.fxView = fxPedalboard
		p.editNotice = ""
	case "space", " ":
		p.switchFX(p.page-delayPage, key, "Space")
	case "f":
		p.openFXPresets()
	case "enter":
		p.fxView = fxNormal
		p.editNotice = ""
	case "esc":
		p.goPage(0)
	}
	return true
}

func (p panel) pedalboardRows(w int, header, footer, reason string) []string {
	f := p.stageSettings().FX.WithDefaults()
	rows := []string{header}
	selectKeys := fmt.Sprintf("%d–%d/5  1–5 Pick  Space  Enter Edit", p.firstCard()+1, p.firstCard()+3)
	if w >= 60 && p.height >= 12 {
		rows = append(rows, p.fxCards(w, f)...)
	} else {
		for col := range 3 {
			i := p.firstCard() + col
			name := [len(fxNames)]string{"Delay", "Comp", "Chorus", "Drive", "Tremolo"}[i]
			e := editor{page: delayPage + i}
			mark := " "
			if p.page == e.page {
				mark = "›"
			}
			title := fmt.Sprintf("%s%d %-6s ", mark, i+1, name)
			row := title + e.presetSummary(f, w-10)
			if e.page == p.page {
				row = accent.Render(row)
			}
			rows = append(rows, ansi.Truncate(row, w, "…"))
		}
	}
	if len(rows)+7 <= p.height && !p.controls.Bypassed() && ansi.StringWidth(p.fxPath()) <= w {
		rows = append(rows, p.fxPath())
	}
	if len(rows)+7 <= p.height {
		rows = append(rows, p.reductionLine(w))
	}
	if len(rows)+7 <= p.height {
		rows = append(rows, p.fxComparisonLine(w, f))
	}
	detail := p.presetSummary(f, w)
	if p.editNotice != "" {
		detail = p.editNotice
	}
	if reason == "" {
		reason = p.warningLine()
	}
	if reason == "" {
		switch {
		case p.controls.Bypassed():
			reason = "Dry BYPASS · b Resume FX"
		case p.demoTick != nil:
			reason = "Demo · dry meters  f Presets"
		default:
			reason = "←→ Select  f Presets (muted)"
		}
	}
	return append(rows, accent.Render(ansi.Truncate(detail, w, "…")),
		p.meterRow("PRE", p.current.Input, p.held.Input, w),
		p.meterRow("POST", p.current.Output, p.held.Output, w),
		ansi.Truncate(reason, w, "…"), selectKeys, strong.Render(footer))
}
