package tui

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
)

func (p *panel) toggleFX() {
	f := p.stageSettings().FX
	enabled := fxEnabled(f)
	key := "right"
	if enabled[p.page-delayPage] {
		key = "left"
	}
	field := p.field
	p.field = 0
	p.editKey(key)
	p.field = field
}

func (e editor) syncedTime(f dsp.FX) bool {
	return e.page == delayPage && e.field == 2 && f.Delay.Sync != ""
}

// Search and editing show the effective time. Save diffs still compare the stored time.
func (e editor) fxDisplay(f dsp.FX, bpm int) string {
	if e.syncedTime(f) {
		return fmt.Sprintf("Time  %.1f ms @ %d BPM", float64(f.Delay.Frames(bpm))/48, bpm)
	}
	return e.fxParameter(&f, 0)
}

func fxEnabled(f dsp.FX) [len(fxNames)]bool {
	return [len(fxNames)]bool{f.Delay.Enabled, f.Compressor.Enabled, f.Chorus.Enabled, f.Drive.Enabled, f.Tremolo.Enabled}
}

// Keep three full-size cards visible even on small terminals.
func (e editor) firstCard() int { return max(0, e.page-delayPage-2) }

func fxLights(f dsp.FX) string {
	led := func(active bool) string {
		if active {
			return "●"
		}
		return "○"
	}
	status := "DLY" + led(f.Delay.Enabled) + " CMP" + led(f.Compressor.Enabled) + " CHO" + led(f.Chorus.Enabled)
	if f.Drive.Enabled {
		status += " DRV●"
	}
	if f.Tremolo.Enabled {
		status += " TRM●"
	}
	return status
}

func fxStatus(f dsp.FX) string {
	return "DLY " + on(f.Delay.Enabled) + "  CMP " + on(f.Compressor.Enabled) + "  CHO " + on(f.Chorus.Enabled) + "  DRV " + on(f.Drive.Enabled) + "  TRM " + on(f.Tremolo.Enabled)
}

var fxControls = [...][]string{
	{
		"Space switches Delay on or off",
		"Sync to tempo · 1/8. = dotted eighth",
		"Time between repeats",
		"Feedback controls repeat decay",
		"Level of the repeats",
		"Darken each repeat",
		"Skip echo wait · POST + Keep Dry",
		"Keep full dry level · check POST",
		"Let echoes decay after Delay OFF",
		"PRE before stages · POST after Chorus",
	},
	{
		"Space switches Compressor on or off",
		"Level where compression starts",
		"Compression above threshold",
		"How quickly compression starts",
		"How quickly gain recovers",
		"Soften gain changes on low notes",
		"Gain after compression",
	},
	{
		"Space switches Chorus on or off",
		"Modulation speed",
		"Pitch variation",
		"Balance of dry and modulated tone",
		"Stereo spread of modulation",
	},
	{"Space switches Drive on or off", "Gain before clipping", "Higher is brighter", "Wet output trim", "Blend dry and driven tone", "Before clipping · Off or 60–180 Hz"},
	{"Space switches Tremolo on or off", "Modulation speed", "Maximum attenuation", "Sine to rounded pulse"},
}

func (e editor) fxHint(f dsp.FX) string {
	if e.syncedTime(f) {
		return "Tempo locked · Sync OFF to edit"
	}
	hint := fxControls[e.page-delayPage][e.field]
	n := e.fxNumber(&f)
	if n.assign == nil {
		return hint
	}
	return fmt.Sprintf("%g…%g · %s", n.low, n.high, hint)
}

func (e editor) fxScale(f dsp.FX) (float64, bool) {
	n := e.fxNumber(&f)
	if n.assign == nil {
		return 0, false
	}
	return max(0, min(1, (n.value-n.low)/(n.high-n.low))), true
}

func (p panel) fxCards(w int, f dsp.FX) []string {
	f = f.WithDefaults()
	pos := "POST"
	if f.Delay.Pre {
		pos = "PRE"
	}
	labels := []string{
		fmt.Sprintf("%.1f ms · %s", float64(f.Delay.Frames(p.controls.DelayTempo()))/48, pos),
		fmt.Sprintf("%d dB · %d:1", f.Compressor.Threshold, f.Compressor.Ratio),
		fmt.Sprintf("%.2f Hz · %d%%", f.Chorus.Rate, f.Chorus.Depth),
		fmt.Sprintf("+%d dB · %d Hz", f.Drive.GainDB, f.Drive.ToneHz),
		fmt.Sprintf("%.2f Hz · %d%%", f.Tremolo.Rate, f.Tremolo.Depth),
	}
	enabled := fxEnabled(f)
	var cards []string
	for col := range 3 {
		i := p.firstCard() + col
		name := fxNames[i]
		title := strings.ToUpper(name)
		if i == p.page-delayPage {
			title = "› " + title
		}
		width := (col+1)*(w-2)/3 - col*(w-2)/3
		if ansi.StringWidth(title)+4 <= width-2 {
			title += fmt.Sprintf(" [%d]", i+1)
		}
		card := stageCard(title, labels[i], !enabled[i], i)
		if enabled[i] && p.showFXLevels() && !p.meterModeChanged {
			peaks := p.insertPeaks(delayPage + i)
			pair := peakDB(peaks.Input) + "→" + peakDB(peaks.Output)
			if ansi.StringWidth(card.detail+" "+pair) <= width-2 {
				card.detail += " " + pair
			}
		}
		cards = append(cards, card.view(width, steel.Background(knobLights[i%len(knobLights)])))
	}
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, cards[0], " ", cards[1], " ", cards[2]), "\n")
}

func (p panel) fxDials(w int, f dsp.FX) []string {
	var knobs []string
	var styles []lipgloss.Style
	for i := range p.fieldCount() {
		e := p.editor
		e.field = i
		x, ok := e.fxScale(f)
		if !ok {
			continue
		}
		label, _, _ := strings.Cut(e.fxParameter(&f, 0), "  ")
		style := steel.Foreground(brass)
		if i == p.field {
			label = "› " + label
			style = focus
		}
		d := dial(x)
		knobs = append(knobs, label+"\n"+strings.Join(d[:], "\n"))
		styles = append(styles, style)
	}
	for i, k := range knobs {
		width := (i+1)*w/len(knobs) - i*w/len(knobs)
		knobs[i] = styles[i].Align(lipgloss.Center).Width(width).Render(k)
	}
	return strings.Split(lipgloss.JoinHorizontal(lipgloss.Top, knobs...), "\n")
}

func (p panel) fxRows(w, available int) []string {
	f := p.stageSettings().FX
	// Keep the pedal cards at 80×24 and scroll the longer Delay list.
	spare := available - p.visibleFields()
	if w >= wideBody && p.baseline != nil && !p.chainChanged && spare > 0 {
		spare--
	}
	var rows []string
	// Reserve a meter row even when only the selected control fits.
	meter := p.page == compressorPage && available >= 2
	budget := spare
	if meter {
		budget--
	}
	level := p.fxLevelLine(f, w)
	if available < 2 || meter && available < 3 {
		level = ""
	}
	if level != "" {
		budget--
	}
	needed := 2 // one field and the status row
	if meter {
		needed++
	}
	if level != "" {
		needed++
	}
	if budget >= 5 && w >= 60 {
		rows = p.fxCards(w, f)
	} else if budget > 0 || (budget < 0 && available >= needed) {
		status := fxStatus(f)
		if ansi.StringWidth(status) > w {
			status = fxLights(f)
		}
		rows = []string{strong.Render(status)}
	}
	if meter {
		rows = append(rows, accent.Render(p.reductionLine(w)))
	}
	if level != "" {
		rows = append(rows, level)
	}
	if spare > len(rows) && !p.controls.Bypassed() {
		if path := p.fxPath(); ansi.StringWidth(path) <= w {
			rows = append(rows, path)
		}
	}
	// Keep the Rig baseline on wide screens. Otherwise share the field
	// rows with a preview instead of displacing the pedal cards.
	inline := w >= 75 && (w < wideBody || p.baseline == nil || p.chainChanged) && available-len(rows) >= 6
	if !inline && spare-len(rows) >= 6 {
		h := min(8, spare-len(rows))
		width := (w - 3) / 2
		if diff := p.fxDiffRows(f, width); w >= 75 && h >= len(diff) {
			rows = append(rows, joinPanes(p.fxGraphRows(f, width, h), diff, width, width)...)
		} else {
			rows = append(rows, p.fxGraphRows(f, w, h)...)
		}
	}
	if spare >= len(rows)+4 && w >= 80 && (!inline || available-len(rows) >= 10) {
		rows = append(rows, p.fxDials(w, f)...)
	}
	if inline {
		width := (w - 3) / 2
		fields := p.editRows(width, available-len(rows))
		for len(fields) < 6 {
			fields = append(fields, "")
		}
		return append(rows, joinPanes(fields, p.fxGraphRows(f, width, 6), width, width)...)
	}
	return append(rows, p.editRows(w, available-len(rows))...)
}

func (p panel) fxPath() string {
	fx := p.stageSettings().FX
	before, after := "", ""
	if fx.Delay.Pre {
		before = " → Delay " + on(fx.Delay.Enabled)
	} else {
		after = " → Delay " + on(fx.Delay.Enabled)
	}
	if fx.Tremolo.Enabled {
		after += " → Tremolo"
	}
	if fx.Drive.Enabled {
		before = " → Drive" + before
	}
	pitch := ""
	if p.controls.Settings().Pitch.Semitones != 0 {
		pitch = "Pitch → "
	}
	return "Gate → " + pitch + "Comp " + on(fx.Compressor.Enabled) + before + " → Stages → Chorus " + on(fx.Chorus.Enabled) + after + " → EQ"
}
