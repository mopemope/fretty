package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

// Resolve saved names on navigation, never on the meter refresh path.
func (p *panel) cacheNextRig() {
	p.nextRig = ""
	if !p.playView || p.browser == nil {
		return
	}
	s := p.browser.session
	if n := len(s.Show.Songs); n > 1 {
		e, status := s.ResolveRig(s.Show.Songs[s.SongIndex%n].Rig)
		p.nextRig = string(status)
		if status == library.RigSlotReady {
			p.nextRig = cleanLabel(e.Name)
		}
	}
}

func (p panel) sceneCards(w int) []string {
	bank, _ := p.browser.session.Show.Bank(p.rigRef())
	valid := bank.Count == len(p.rig.Blocks) && bank.Chain == library.SceneChain(p.rig)
	active := p.sceneIndex()
	width := (w - 4) / 3
	var cards []string
	for i, slot := range bank.Slots {
		label := fmt.Sprintf("%c   —", 'A'+i)
		style := border
		if valid && slot != nil {
			label = fmt.Sprintf("%c   F%d %s", 'A'+i, 7+i, cleanLabel(slot.Name))
			style = strong
			if active == i+1 {
				label = "› " + label
				style = focus
			}
		}
		frame := lipgloss.RoundedBorder()
		if valid && slot != nil && active == i+1 {
			frame = lipgloss.ThickBorder()
		}
		cards = append(cards, style.Border(frame).Width(width).Align(lipgloss.Center).Render(ansi.Truncate(label, width-2, "…")))
	}
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, cards[0], "  ", cards[1], "  ", cards[2]), "\n")
}

func (p panel) midiStatus() string {
	if p.midiUnavailable {
		return "MIDI unavailable"
	}
	if p.browser == nil || p.browser.session.MIDIDevice == "" {
		return "MIDI OFF"
	}
	s := p.browser.session
	if s.ShowError != nil {
		return p.midiHint()
	}
	if pedal := p.outputPedal; pedal.seen && s.MIDIOutput.Pickup {
		if p.output < pedal.low || p.output > pedal.high {
			return fmt.Sprintf("MIDI Pick-Up · OUTPUT %+d dB outside pedal range", p.output)
		}
		if pedal.last != p.output {
			arrow := "↑"
			if pedal.last > p.output {
				arrow = "↓"
			}
			return fmt.Sprintf("MIDI Pick-Up · OUTPUT %+d dB / pedal %+d dB %s", p.output, pedal.last, arrow)
		}
	}
	if hint := p.midiHint(); hint != "" {
		for _, binding := range s.Show.Bindings {
			hint += fmt.Sprintf("   CC%d %s", binding.CC, binding.Action)
		}
		return hint
	}
	return "MIDI ON   CC85 Drums  86 Click  87 Record"
}

func (p panel) performance(w int, header, footer, model, reason, detail string, required, keys []string) []string {
	lines := []string{header}
	if p.canRecord() && !p.take.Busy() {
		rec := "v Record   Shift+V DI (30s)   Alt+V Mix+DI (30s)"
		if p.muted {
			rec = "u Unmute → " + rec
		}
		lines = append(lines, "REC OFF   "+rec)
	}
	lines = append(lines, required...)
	for _, msg := range []string{reason, detail} {
		if msg != "" {
			lines = append(lines, msg)
		}
	}
	// Reserve levels and transport before fitting the optional performance details.
	tail := p.levelRows(w, true)
	tail = append(tail, strong.Render(footer))
	room := p.height - 2 - len(lines) - len(tail)
	var body []string
	if model != "" {
		body = append(body, focus.Width(w).Align(lipgloss.Center).Render(ansi.Truncate(model, w, "…")))
	}
	if p.canPerform() {
		body = append(body, section("SHOW   "+cleanLabel(p.songStatus()), w))
		body = append(body, p.sceneCards(w)...)
		if n := len(p.browser.session.Show.Songs); n > 1 {
			s := p.browser.session
			next := "Ctrl+→ Next  "
			if p.take.Busy() {
				next = "Next (locked)  "
			}
			body = append(body, next+ansi.Truncate(cleanLabel(s.Show.Songs[s.SongIndex%n].Name), w/2, "…")+"  · Rig "+p.nextRig)
		}
	}
	if !p.canPerform() && p.hasEffects && !p.controls.Bypassed() && room >= 14 {
		body = append(body, p.signalRack(w, 6)...)
	}
	if slots := p.playSlots(w); slots != "" {
		body = append(body, slots)
	}
	if p.latest != nil {
		beat := fmt.Sprintf("RHYTHM   %d BPM", p.click.BPM)
		pos := p.controls.RhythmPosition()
		if p.clicking {
			bar, position := pos.Bar, pos.Beat
			if bar > 0 {
				beat += fmt.Sprintf("    BAR %03d   ", bar)
			} else if position > 0 {
				beat += "   COUNT IN   "
			}
			beats := dsp.MeterBeats(p.click.Meter)
			for i := 1; i <= beats; i++ {
				dot := fmt.Sprintf("·%d·", i)
				if position == i {
					dot = fmt.Sprintf("[●%d●]", i)
				}
				if beats == 6 {
					beat += fmt.Sprintf(" %5s", dot)
				} else if position == i {
					beat += "  " + dot + "  "
				} else {
					beat += "   " + dot + "   "
				}
			}
		}
		body = append(body, panelSection(beat, w, p.clicking))
		for _, row := range p.clickLinesAt(w, pos) {
			body = append(body, strong.Render(row))
		}
	}
	if p.hasEffects {
		stages := p.stageSummary()
		if stages == "" && p.rig != nil {
			var switches []string
			settings := p.controls.Settings()
			for i, b := range p.rig.Blocks {
				if b.Role == "pedal" {
					switches = append(switches, cleanLabel(b.ID)+" "+on(!settings.Blocks[i].Bypass))
				}
			}
			stages = strings.Join(switches, "   ")
		}
		if p.controls.Bypassed() {
			stages = "BYPASSED"
		}
		if stages != "" {
			stages = "   [ " + strings.ReplaceAll(stages, "  ", " ]  [ ") + " ]"
		}
		body = append(body, accent.Render(p.bypassAction()+stages))
	}
	if p.hasFXSource() && !p.controls.Bypassed() {
		fx := p.stageSettings().FX
		status := "[ Comp " + on(fx.Compressor.Enabled) + " ]   [ Chorus " + on(fx.Chorus.Enabled) + " ]   [ Delay " + on(fx.Delay.Enabled) + " ]"
		if fx.Drive.Enabled || fx.Tremolo.Enabled {
			status = fxStatus(fx)
			if ansi.StringWidth(status) > w {
				status = fxLights(fx)
			}
		}
		body = append(body, status)
	}
	body = append(body, p.midiStatus())
	body = append(body, keys...)
	lines = append(lines, body[:min(len(body), max(0, room))]...)
	lines = append(lines, make([]string, max(0, min(p.height-2, 30)-len(lines)-len(tail)))...)
	return append(lines, tail...)
}
