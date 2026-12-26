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
	enabled := [...]bool{f.Delay.Enabled, f.Compressor.Enabled, f.Chorus.Enabled}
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

func fxStatus(f dsp.FX) string {
	return "DLY " + on(f.Delay.Enabled) + "  CMP " + on(f.Compressor.Enabled) + "  CHO " + on(f.Chorus.Enabled)
}

type fxControl struct {
	low, high float64
	hint      string
}

var fxControls = [...][]fxControl{
	{
		{hint: "Space switches Delay on or off"},
		{hint: "Sync to tempo · 1/8. = dotted eighth"},
		{1, 1500, "Time between repeats"},
		{0, 95, "Feedback controls repeat decay"},
		{0, 100, "Level of the repeats"},
		{hint: "Keep full dry level · check POST"},
		{hint: "Let echoes decay after Delay OFF"},
		{hint: "PRE before stages · POST after Chorus"},
	},
	{
		{hint: "Space switches Compressor on or off"},
		{-60, 0, "Level where compression starts"},
		{1, 20, "Compression above threshold"},
		{1, 100, "How quickly compression starts"},
		{10, 2000, "How quickly gain recovers"},
		{hint: "Soften gain changes on low notes"},
		{-12, 12, "Gain after compression"},
	},
	{
		{hint: "Space switches Chorus on or off"},
		{.1, 5, "Modulation speed"},
		{0, 100, "Pitch variation"},
		{0, 100, "Balance of dry and modulated tone"},
		{0, 100, "Stereo spread of modulation"},
	},
}

func (e editor) fxHint(f dsp.FX) string {
	if e.syncedTime(f) {
		return "Tempo locked · Sync OFF to edit"
	}
	c := fxControls[e.page-delayPage][e.field]
	if c.high == c.low {
		return c.hint
	}
	return fmt.Sprintf("%g…%g · %s", c.low, c.high, c.hint)
}

func (e editor) fxScale(f dsp.FX) (float64, bool) {
	c := fxControls[e.page-delayPage][e.field]
	if c.low == c.high || e.syncedTime(f) {
		return 0, false
	}
	x := e.editNumber(&dsp.Edit{FX: f}).value
	return max(0, min(1, (x-c.low)/(c.high-c.low))), true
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
	}
	enabled := []bool{f.Delay.Enabled, f.Compressor.Enabled, f.Chorus.Enabled}
	var cards []string
	for i, name := range fxNames {
		title := strings.ToUpper(name)
		if i == p.page-delayPage {
			title = "› " + title
		}
		width := (i+1)*(w-2)/3 - i*(w-2)/3
		if ansi.StringWidth(title)+4 <= width-2 {
			title += fmt.Sprintf(" [%d]", i+1)
		}
		card := stageCard(title, labels[i], !enabled[i], i)
		cards = append(cards, card.view(width, steel.Background(knobLights[i])))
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
	spare := available - p.fieldCount()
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
	if budget >= 5 && w >= 60 {
		rows = p.fxCards(w, f)
	} else if budget > 0 || (budget < 0 && available >= 2 && (!meter || available >= 3)) {
		rows = []string{strong.Render(fxStatus(f))}
	}
	if meter {
		rows = append(rows, accent.Render(p.reductionLine(w)))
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
	pitch := ""
	if p.controls.Settings().Pitch.Semitones != 0 {
		pitch = "Pitch → "
	}
	return "Gate → " + pitch + "Comp " + on(fx.Compressor.Enabled) + before + " → Stages → Chorus " + on(fx.Chorus.Enabled) + after + " → EQ"
}
