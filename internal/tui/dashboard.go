package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

var (
	accent = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.ANSIColor(6))
	strong = lipgloss.NewStyle().Bold(true)
	rule   = lipgloss.NewStyle().Faint(true)
)

func section(label string, w int) string {
	return accent.Render(label) + rule.Render(" "+strings.Repeat("─", max(0, w-ansi.StringWidth(label)-1)))
}

func (p panel) playingFrame(w int, state string) (header, footer, reset string) {
	title := "FRETTY  Amp"
	if p.page != 0 {
		title = p.screenName() + " e Next"
	}
	mode := ""
	if p.hasEffects {
		mode = "NAM"
		if p.rig != nil {
			mode = "RIG"
		}
		if p.controls.Bypassed() {
			mode = "Dry BYPASS"
		}
	}
	footer = "m Mute q Quit"
	if p.canGoBack() {
		footer += " Esc Back"
	}
	if p.canNavigate() {
		footer += " F1 Go to"
	}
	if p.canHelp() {
		if ansi.StringWidth(footer+" ? Help") <= w {
			footer += " ? Help"
		} else {
			footer += " ?"
		}
	}
	reset = "r Clear peaks"
	if ansi.StringWidth(footer+" "+reset) <= w {
		footer += " " + reset
		reset = ""
	}
	if p.muted {
		if ansi.StringWidth(footer+" u Unmute") <= w {
			footer = strings.Replace(footer, "m Mute", "m Mute u Unmute", 1)
		} else if p.page == 0 {
			state += " u Unmute"
		}
	}
	if mode != "" {
		if ansi.StringWidth(title+" "+mode+" "+state) > w {
			if p.page == 0 {
				title = "FRETTY"
			} else {
				title = p.screenName()
			}
		}
		title += " " + mode
	}
	header = accent.Render(title) + strings.Repeat(" ", max(0, w-ansi.StringWidth(title)-ansi.StringWidth(state))) + state

	return
}

func (p panel) gainMemory() string {
	if p.memoryB {
		return "GAIN B"
	}
	return "GAIN A"
}

func (p panel) ampControls(w int, reset string) (model, summary string, loads, keys []string) {
	var load string
	label := "MODEL   "
	if p.hasEffects && p.height < 18 {
		label = p.gainMemory() + "  MODEL "
	}
	model = label + p.name
	if p.amp != nil && !p.hasEffects {
		model = "Dry · BYPASS"
	}
	if p.hasTones() && p.canNavigate() {
		load = shortHelp(binding("o", "Tones"))
		if p.amp != nil && p.amp.Audition.Hash != "" {
			load += " → k Keep in My Tones"
		}
	}
	if p.canOpenRigSlots() {
		load = strings.TrimSpace("F11 Rigs  " + load)
	}
	if load != "" && w >= 52 {
		load = "LOAD    " + load
	}
	loads = packKeys(w, append([]string{load}, p.libraryActions()...)...)
	keys = p.playActions()
	// Share the last Library row with editing controls on short terminals.
	if p.height == 10 && len(loads) > 1 && len(keys) > 0 {
		last := len(loads) - 1
		packed := packKeys(w, append(loads[last:], keys...)...)
		loads[last] = packed[0]
		keys = packed[1:]
	}
	if p.latest != nil {
		click := fmt.Sprintf("k Click %s %3d BPM", on(p.clicking), p.bpm)
		if w >= 52 {
			click += "  [ ] Tempo"
		}
		keys = append(keys, click)
	}
	keys = append(keys, shortHelp(binding("↑↓ Tab", "Select"), binding("←→", "1 dB"), binding("0", "Reset")), reset)
	if p.hasEffects {
		keys = append(keys, shortHelp(binding("b", "Bypass"), binding("a", "Gain A/B")))
	}
	keys = packKeys(w, keys...)
	summary = "Input → Dry → Output"
	if p.hasEffects && !p.controls.Bypassed() {
		summary = "Input → NAM → Output"
		if p.rig != nil {
			summary = "Input → Rig → Output"
		}
	}
	return
}

func (p panel) playingLines(w int, state string) []string {
	header, footer, reset := p.playingFrame(w, state)
	input, output := gainRow("INPUT", p.input, !p.outputSelected, w), gainRow("OUTPUT", p.output, p.outputSelected, w)
	clip := p.clipHint()
	required := p.recordingLines(w)
	var model, summary, switchDetail string
	var loads, keys []string
	if p.page != 0 {
		var editKeys string
		model, summary, input, output, editKeys = p.renderEdit(w, p.controls)
		input = accent.Render(input)
		keys = []string{editKeys, reset}
		if p.page == 1 || p.page == 3 {
			required = append([]string{model}, required...)
			model = ""
			if p.height == 10 && clip != "" && len(required) == 4 {
				// Keep the stage, file and directory without the separate Saved label.
				required = append(required[:1], required[2:]...)
			}
		}
	} else {
		model, summary, loads, keys = p.ampControls(w, reset)
		if p.amp != nil && p.amp.Notice != "" {
			required = append(required, p.amp.Notice)
		}
		if p.browser != nil && p.browser.restartLabel != "" {
			model = ""
		}
	}
	if b := p.browser; b != nil {
		if b.session.Return != nil {
			required = append(required, "Preview   y Keep / n Revert")
			if b.status != "" {
				switchDetail = fmt.Sprintf("%q", b.status)
			}
		}
		if b.notice != "" {
			required = append(required, b.notice)
			if b.status != "" {
				switchDetail = fmt.Sprintf("%q", b.status)
			}
		}
		if b.restartLabel != "" {
			switchDetail = b.restartLabel
		}
	}
	if clip != "" {
		if p.page == 1 || p.page == 3 {
			clip = "j/l  " + clip
		}
		required = append(required, clip)
	}

	// Reserve the header, both gain/meter pairs and transport before hints.
	room := p.height - 6 - len(required)
	take := func(row string) string {
		if row == "" || room <= 0 {
			return ""
		}
		room--
		return row
	}
	if row := take(switchDetail); row != "" {
		required = append(required, row)
	}
	var top []string
	for i, row := range loads {
		if i > 0 && model != "" && room <= 1 {
			break
		}
		if hint := take(row); hint != "" {
			top = append(top, accent.Render(hint))
		}
	}
	model = take(model)
	var shortcuts []string
	for _, key := range keys {
		if row := take(key); row != "" {
			shortcuts = append(shortcuts, row)
		}
	}
	summary = take(summary)
	lines := []string{header}
	if room >= 4 {
		lines = append(lines, section("SOUND", w))
		shortcuts = append(shortcuts, "")
		room -= 2
	}
	spaced := room >= 6 && p.page == 0 && p.rig == nil
	if spaced {
		lines = append(lines, "")
		room--
	}
	lines = append(lines, top...)
	if model != "" {
		if spaced && len(top) > 0 {
			lines = append(lines, "")
			room--
		}
		lines = append(lines, strong.Render(ansi.Truncate(model, w, "…")))
	}
	if summary != "" {
		if spaced {
			lines = append(lines, "")
			summary = "PATH    " + summary
			room--
		}
		lines = append(lines, summary)
	}
	if room >= 2 {
		shortcuts = append([]string{section("KEYS", w)}, shortcuts...)
		room--
	}
	if room >= 1 {
		label := "LEVELS"
		if p.page != 0 {
			label = "EDIT"
		} else if p.hasEffects && p.height >= 18 {
			label += "   " + p.gainMemory()
		}
		required = append(required, section(label, w))
		room--
	}
	if room >= 4 && p.rig != nil && p.page == 0 && !p.controls.Bypassed() {
		v := p.controls.Settings()
		lines = append(lines, "", section(fmt.Sprintf("RIG  %d of %d", min(room-3, len(p.rig.Blocks)), len(p.rig.Blocks)), w))
		room -= 2
		for i, b := range p.rig.Blocks {
			if room == 1 {
				break
			}
			setting := v.Blocks[i]
			row := fmt.Sprintf("%2d  %-4s  %-3s  Mix %3.0f%%  %s", i+1, branchLabel(b.Branch), on(!setting.Bypass), 100*setting.Mix, cleanLabel(b.ID))
			lines = append(lines, ansi.Truncate(row, w, "…"))
			room--
		}
	}
	if room >= 3 && p.page == 0 {
		hint := "←→ Adjust input before effects"
		if p.outputSelected {
			hint = "←→ Adjust final output level"
		}
		if p.amp != nil && !p.hasEffects && p.canNavigate() && p.amp.Disabled == "" {
			hint = "o Tones → Choose a NAM → Enter"
		}
		required = append(required, hint)
		shortcuts = append([]string{""}, shortcuts...)
		room -= 2
	}
	lines = append(lines, make([]string, max(0, room))...)
	lines = append(lines, required...)
	lines = append(lines, input, meterRow("PRE", p.current.Input, p.held.Input, w), output, meterRow("POST", p.current.Output, p.held.Output, w))
	lines = append(lines, shortcuts...)
	return append(lines, strong.Render(footer))
}
