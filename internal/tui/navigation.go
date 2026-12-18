package tui

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

func (p panel) canHelp() bool {
	b := p.browser
	return !p.small() && !p.blurred && (b == nil || !b.visible && !b.busy && !b.switching && b.exitAction == "" && b.showList() && b.session.Return == nil)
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

func (p panel) actions(w int) []string {
	var keys []string
	if p.browser != nil && p.browser.session.Return == nil {
		keys = append(keys, "i Open Library (muted)")
		if !p.muted && p.browser.session.Evaluate != nil {
			keys = append(keys, "g Open Live Library")
		}
	}
	if p.latest != nil {
		keys = append(keys, "t Tuner")
	}
	if p.rig != nil && p.page == 0 {
		keys = append(keys, "e Edit")
	}
	if p.recorder != nil && p.page == 0 && p.demoTick == nil && p.browser == nil && !p.take.Busy() {
		if p.muted {
			keys = append(keys, "Unmute with u before recording")
		} else {
			keys = append(keys, "v Record")
		}
	}
	return packKeys(w, keys...)
}

func (p panel) helpLines(w int, state string) []string {
	lines := []string{"Help / " + p.screenName() + "  " + state, "Esc or ? Close  m Mute  q Quit"}
	lines = append(lines, p.recordingLines(w)...)
	if hint := p.clipHint(); hint != "" {
		lines = append(lines, "CLIP "+hint)
	}
	switch {
	case p.comparison != nil:
		lines = append(lines, "c Switch model  u Play from start", "←→ Output  0 Reset  r Clear peaks")
	case p.tuning():
		lines = append(lines, "Esc Back / t Back  u Unmute dry", "F6 Guide  0 Chromatic  1–6 Lock", "d Drop D  F7/F8 A4 −/+  F9 440 Hz", "r Clear peaks")
	default:
		if p.page != 0 {
			lines = append(lines, "e Next  Esc Back  j/l Stage", "↑↓ / Tab Select  ←→ Change")
		} else {
			lines = append(lines, "↑↓ / Tab Select  ←→ 1 dB  0 Reset")
		}
		if p.amp != nil {
			lines = append(lines, "o Tones · No Rig needed")
		}
		lines = append(lines, "F1 Go to a panel after closing Help")
		if p.page == 0 && p.browser != nil {
			lines = append(lines, "o Tones  F11 Recall a Rig slot")
		}
		lines = append(lines, p.actions(w)...)
		lines = append(lines, "u Unmute  r Clear peaks")
		if p.hasEffects {
			lines = append(lines, "b Bypass  a Gain A/B")
		}
		if p.latest != nil {
			lines = append(lines, "k Click (live)  [ ] Tempo")
		}
		if p.amp == nil && p.page == 0 && (!p.hasEffects || p.controls.Bypassed()) {
			lines = append(lines, "No NAM needed for dry play", "Add your first NAM (README)")
		}
	}
	return lines[:min(len(lines), p.height)]
}

func (p panel) playingLines(w int, state string) []string {
	title := "FRETTY  " + p.screenName()
	if p.page != 0 {
		title = p.screenName() + " e Next"
	}
	if p.hasEffects {
		mode := "NAM"
		if p.rig != nil {
			mode = "RIG"
		}
		if p.controls.Bypassed() {
			mode = "BYPASS"
		}
		title += "  " + mode
		if ansi.StringWidth(title+" [b] Switch "+state) <= w {
			title += " [b] Switch"
		}
	}
	footer := "m Mute q Quit"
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
	reset := "r Clear peaks"
	if ansi.StringWidth(footer+" "+reset) <= w {
		footer += " " + reset
		reset = ""
	}
	if p.muted {
		if ansi.StringWidth(footer+" u Unmute") <= w {
			footer = strings.Replace(footer, "m Mute", "m Mute u Unmute", 1)
		} else {
			title = strings.TrimSuffix(title, " [b] Switch")
			if ansi.StringWidth(title+" "+state+" u Unmute") <= w {
				state += " u Unmute"
			}
		}
	}
	header := title + strings.Repeat(" ", max(0, w-ansi.StringWidth(title)-ansi.StringWidth(state))) + state

	input, output := gainRow("INPUT", p.input, !p.outputSelected, w), gainRow("OUTPUT", p.output, p.outputSelected, w)
	label := "MODEL   "
	if p.hasEffects {
		label = "GAIN A  MODEL "
		if p.memoryB {
			label = "GAIN B  MODEL "
		}
	}
	model := label + ansi.Truncate(p.name, w-len(label), "…")
	clip := p.clipHint()
	switchDetail := ""
	var required, optional []string
	if p.page != 0 {
		var stage, summary, keys string
		stage, summary, input, output, keys = p.renderEdit(w, p.controls)
		model = stage
		recording := p.recordingLines(w)
		if p.page == 1 || p.page == 3 {
			required = append(required, stage)
			model = ""
			if p.height == 10 && clip != "" && len(recording) == 3 {
				// The file and directory identify the saved take. Drop its
				// separate status line to keep the selected stage and warning.
				recording = recording[1:]
			}
		}
		required = append(required, recording...)
		optional = append(optional, keys, summary)
	} else {
		required = p.recordingLines(w)
		if p.browser != nil && p.browser.restartLabel != "" {
			model = ""
		}
		if p.amp != nil {
			title := "Dry · BYPASS"
			if p.hasEffects && !p.controls.Bypassed() {
				title = p.name
			}
			header = strings.TrimSuffix(state, " u Unmute") + " · " + title
			model = "o Tones"
			if p.amp.Audition.Hash != "" {
				model += " → k Keep in My Tones"
			}
			if p.hasEffects {
				memory := "A"
				if p.memoryB {
					memory = "B"
				}
				model += "  b Bypass  GAIN " + memory
			}
			if p.amp.Notice != "" {
				required = append(required, p.amp.Notice)
			}
			if p.muted && !strings.Contains(footer, "u Unmute") {
				footer = "m Mute u Unmute q Quit F1 Go to ?"
			}
		} else if p.canOpenRigSlots() {
			required = append(required, "F11 Rigs  o Tones")
		}
		if p.rig != nil && p.controls.Bypassed() {
			model = "Dry · BYPASS"
		}
		optional = p.actions(w)
		if w >= 60 && (p.amp != nil || p.rig != nil) {
			route := "Input → Dry → Output"
			if p.hasEffects && !p.controls.Bypassed() {
				route = "Input → NAM → Output"
				if p.rig != nil {
					route = "Input → Rig → Output"
				}
			}
			optional = append(optional, route)
		}
		optional = append(optional, packKeys(w, "↑↓ Tab ←→ 0 Reset", reset)...)
		if p.latest != nil {
			optional = append(optional, fmt.Sprintf("[k] %s %3d BPM [ ]", on(p.clicking), p.bpm))
		}
		if p.hasEffects {
			optional = append(optional, "[a] Gain A/B")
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
	// Reserve both meters and controls, the header and the safety footer.
	room := p.height - 6 - len(required)
	if switchDetail != "" && room > 0 {
		required = append(required, switchDetail)
		room--
	}
	if model != "" && room > 0 {
		required = append([]string{model}, required...)
		room--
	}
	for _, row := range optional {
		if row != "" && room > 0 {
			required = append(required, row)
			room--
		}
	}
	for len(required) < 4 {
		required = append(required, "")
	}
	lines := []string{header, required[0], required[1], input, meterRow("PRE", p.current.Input, p.held.Input, w), output, meterRow("POST", p.current.Output, p.held.Output, w)}
	lines = append(lines, required[2:]...)
	return append(lines, footer)
}
