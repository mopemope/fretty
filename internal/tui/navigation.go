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

func (p panel) libraryActions() []string {
	var keys []string
	if p.browser != nil && p.browser.session.Return == nil {
		keys = append(keys, "i Open Library (muted)")
		if !p.muted && p.browser.session.Evaluate != nil {
			keys = append(keys, "g Open Live Library")
		}
	}
	return keys
}

func (p panel) playActions() []string {
	var keys []string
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
	return keys
}

func (p panel) helpHeader(w int, state string) []string {
	lines := []string{"Help / " + p.screenName() + "  " + state, "Esc or ? Close  m Mute  q Quit"}
	lines = append(lines, p.recordingLines(w)...)
	if hint := p.clipHint(); hint != "" {
		lines = append(lines, "CLIP "+hint)
	}
	return lines
}

func (p panel) helpBody(w int) []string {
	var lines []string
	switch {
	case p.comparison != nil:
		lines = append(lines, "c Switch model  u Play from start", "←→ Output  0 Reset  r Clear peaks")
	case p.tuning():
		lines = append(lines, "Esc Back / t Back  u Unmute dry", "F6 Guide  0 Chromatic  1–6 Lock", "d Drop D  F7/F8 A4 −/+  F9 440 Hz", "r Clear peaks")
	default:
		if p.latest != nil {
			lines = append(lines, "u Unmute then k Click on/off (4/4)")
			if !p.stageMix.chain {
				lines = append(lines, "[ Slower   ] Faster  (40–240 BPM)")
			}
			lines = append(lines, ", Quieter  . Louder  (1 dB)", "Tempo and volume auto-save on exit")
		}
		if p.page != 0 {
			lines = append(lines, "e Next  Esc Back  j/l Stage", "↑↓ / Tab Select  ←→ Change")
		} else {
			lines = append(lines, "↑↓ / Tab Select  ←→ 1 dB  0 Reset")
		}
		if p.hasKnobs() {
			lines = append(lines, "1–4 Knobs  ←→ 1 dB  0 Reset", "1 then Enter toggles Gate")
		}
		if p.page == 0 && (p.demoTick != nil || len(p.switchBlocks()) > 0) {
			lines = append(lines, "Enter Chain  ←→ Stage  Space On/Off", "Enter Replace  Del Remove  [ ] Move", "Tab Field  ↑↓ Adjust  Esc Done")
			lines = append(lines, "5 Pedal  6 Amp  7 Cab IR · On/off", "x Mix · ↑↓ Stage  Tab IN/OUT/MIX", "←→ Adjust  0 Reset  x Done")
		}
		if p.demoTick != nil {
			lines = append(lines, "o Tones · Demo NAM or Rig")
		}
		if p.amp != nil {
			lines = append(lines, "o Tones · No Rig needed")
			lines = append(lines, "Shift+A AI  [ Older  ] Newer", "↑↓ Select  Enter Load muted  F5 Scan", "w Next AI · Loaded set only")
			if p.amp.PrepareCab != nil && p.amp.ModelFile != "" {
				lines = append(lines, "c Cab IR · Load or remove muted")
			}
		}
		if p.demoTick != nil || p.amp != nil && p.amp.Disabled == "" && (p.rig != nil || len(p.amp.Blocks) > 0) {
			lines = append(lines, "p Pedal · 1 Add PRE  2 Add POST", "Tab Target  [ ] Move across amp")
		}
		if p.hasAmpEditor() {
			lines = append(lines, "n Amp · Add or replace amp NAM")
		}
		if p.hasSavedRig() && (p.amp != nil || p.demoTick != nil) {
			lines = append(lines, "c Cab IR  s Overwrite  S Save As")
		} else if p.demoTick != nil || p.amp != nil && p.rig != nil {
			lines = append(lines, "c Cab IR  s Save Rig")
		} else if p.amp != nil && len(p.amp.Blocks) > 0 {
			lines = append(lines, "s Save Rig · Mutes before naming")
		}
		lines = append(lines, "F1 Go to a panel after closing Help")
		if p.page == 0 && p.browser != nil {
			lines = append(lines, "o Tones  F11 Recall a Rig slot")
		}
		lines = append(lines, packKeys(w, append(p.libraryActions(), p.playActions()...)...)...)
		lines = append(lines, "u Unmute  r Clear peaks")
		if p.hasEffects {
			lines = append(lines, "b Bypass  a Gain A/B")
		}
		if p.amp == nil && p.page == 0 && (!p.hasEffects || p.controls.Bypassed()) {
			lines = append(lines, "No NAM needed for dry play", "Add your first NAM (README)")
		}
	}
	return strings.Split(ansi.Wrap(strings.Join(lines, "\n"), w, ""), "\n")
}

// Reserve transport, recording and clip information before paging the body.
func (p panel) helpPage(w int, state, key string) ([]string, int) {
	header := p.helpHeader(w, state)
	body := p.helpBody(w)
	n := max(1, p.height-len(header)-1)
	last := max(0, len(body)-n)
	top := scrollTop(key, min(p.helpTop, last), n, last)
	end := min(top+n, len(body))
	lines := append(header, body[top:end]...)
	footer := fmt.Sprintf("↑↓ PgUp/PgDn Home/End  %d–%d/%d", top+1, end, len(body))
	return append(lines, footer), top
}

func (p panel) helpLines(w int, state string) []string {
	lines, _ := p.helpPage(w, state, "")
	return lines
}
