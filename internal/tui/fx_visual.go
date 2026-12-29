package tui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
)

type fxView uint8

const (
	fxNormal fxView = iota
	fxGraph
	fxDiff
	fxPedalboard
)

// Static settings previews. No audio samples, envelope state or LFO clock
// cross into the UI. Each cell has two columns and four rows of dots.
type fxPlot struct {
	width, height int
	dots          []rune
}

func (g fxPlot) dot(x, y int) {
	masks := [4][2]rune{{1, 8}, {2, 16}, {4, 32}, {64, 128}}
	g.dots[(y/4)*g.width+x/2] |= masks[y%4][x%2]
}

func (g fxPlot) y(fraction float64) int {
	return int(math.Round((1 - min(1, max(0, fraction))) * float64(g.height*4-1)))
}

func (g fxPlot) curve(value func(float64) float64) {
	prev := g.y(value(0))
	for x := range 2 * g.width {
		y := g.y(value(float64(x) / float64(2*g.width-1)))
		// Connect steep sections at high rates, including on narrow screens.
		for i := min(prev, y); i <= max(prev, y); i++ {
			g.dot(x, i)
		}
		prev = y
	}
}

func compressorDB(c dsp.Compressor, input float64) float64 {
	threshold := float64(c.Threshold)
	return min(input, threshold) + max(0, input-threshold)/float64(c.Ratio) + float64(c.Makeup)
}

func repeatLevel(d dsp.Delay, index int) float64 {
	return float64(d.Mix) * math.Pow(float64(d.Feedback), float64(index-1))
}

func (p panel) fxGraphRows(f dsp.FX, w, h int) []string {
	f = f.WithDefaults()
	g := fxPlot{width: w - 6, height: h - 2}
	g.dots = make([]rune, g.width*g.height)
	var title, top, bottom, left, right string
	switch p.page {
	case compressorPage:
		c := f.Compressor
		title = fmt.Sprintf("CURVE  %d dB  %d:1  %+d dB", c.Threshold, c.Ratio, c.Makeup)
		top, bottom, left, right = "+12", "-72", "-60", "0 dB in"
		// The dotted vertical line locates the threshold on the input axis.
		knee := int(math.Round(float64(60+c.Threshold) * float64(2*g.width-1) / 60))
		for y := 1; y < g.height*4; y += 3 {
			g.dot(knee, y)
		}
		g.curve(func(x float64) float64 { return (compressorDB(c, -60+60*x) + 72) / 84 })
	case delayPage:
		d := f.Delay
		ms := float64(d.Frames(p.controls.DelayTempo())) / 48
		title = fmt.Sprintf("REPEATS  %.1f ms  FB %.1f%%", ms, 100*d.Feedback)
		top, bottom, left, right = "0dB", "-60", "0", fmt.Sprintf("%.1f ms", 8*ms)
		for i := 1; i <= 8; i++ {
			level := repeatLevel(d, i)
			if level < .001 {
				break
			}
			x := i * (2*g.width - 2) / 8
			for y := g.y(1 + 20*math.Log10(level)/60); y < g.height*4; y++ {
				g.dot(x, y)
				g.dot(x+1, y)
			}
		}
	case tremoloPage:
		d := f.Tremolo
		title = fmt.Sprintf("TREMOLO  %.2f Hz  %d%%", d.Rate, d.Depth)
		top, bottom, left, right = "1", "0", "0", fmt.Sprintf("%.2f s", 2/d.Rate)
		g.curve(func(x float64) float64 { return d.Envelope(2 * x) })
	case drivePage:
		d := f.Drive
		title = fmt.Sprintf("SOFT CLIP  +%d dB  %d%% wet", d.GainDB, d.Mix)
		top, bottom, left, right = "+1", "-1", "-1", "+1 input"
		g.curve(func(x float64) float64 { return .5 + .5*d.Transfer(2*x-1) })
	case chorusPage:
		c := f.Chorus
		span := max(2, 1/c.Rate)
		depth := 8 * float64(c.Depth) / 100
		title = fmt.Sprintf("LFO  %.2f Hz  12 ±%.2f ms", c.Rate, depth)
		top, bottom, left, right = "20ms", "4ms", "0", fmt.Sprintf("%.2f s", span)
		g.curve(func(x float64) float64 { return .5 + depth/16*math.Sin(2*math.Pi*c.Rate*span*x) })
		if c.Width > 0 {
			title = fmt.Sprintf("LFO  %.2f Hz  Width %d%%", c.Rate, c.Width)
			g.curve(func(x float64) float64 { return .5 - depth/16*math.Sin(2*math.Pi*c.Rate*span*x) })
		}
	}
	rows := []string{section(title, w)}
	for i := range g.height {
		label := ""
		if i == 0 {
			label = top
		} else if i == g.height-1 {
			label = bottom
		}
		line := g.dots[i*g.width : (i+1)*g.width]
		for j := range line {
			line[j] += 0x2800
		}
		rows = append(rows, fmt.Sprintf("%4s │", label)+accent.Render(string(line)))
	}
	return append(rows, "     └"+left+strings.Repeat("─", g.width-len(left)-len(right))+right)
}

func (p panel) fxABChanges(current dsp.FX) saveChanges {
	pair := p.pairs[p.page-delayPage]
	if !p.hasPreset(pair.other) {
		return nil
	}
	a, b := current, pair.other
	if pair.b {
		a, b = b, a
	}
	var changes saveChanges
	changes.fxPage(p.editor, "", a, b)
	return changes
}

func (p panel) fxDiffRows(f dsp.FX, w int) []string {
	d := p.fxABChanges(f)
	rows := []string{section("FX A → B", w)}
	if !p.hasPreset(p.pairs[p.page-delayPage].other) {
		return append(rows, "a Start B from A")
	}
	if len(d) == 0 {
		return append(rows, "A and B match")
	}
	return append(rows, d...)
}

// At the minimum 38×10 size reserve six lines for the complete comparison.
// The editor stays active, including confirmation prompts and mute.
func (p panel) fxFocusRows(w int, header, footer, reason string) []string {
	if p.fxView == fxPedalboard {
		return p.pedalboardRows(w, header, footer, reason)
	}
	f := p.stageSettings().FX
	rows := []string{header}
	if p.fxView == fxGraph {
		rows = append(rows, p.fxGraphRows(f, w, min(12, p.height-4))...)
	} else {
		rows = append(rows, p.fxDiffRows(f, w)...)
	}
	if len(rows)+4 <= p.height {
		rows = append(rows, p.fxComparisonLine(w, f))
	}
	if p.page == compressorPage && len(rows)+4 <= p.height {
		rows = append(rows, p.reductionLine(w))
	}
	if len(rows)+5 <= p.height {
		rows = append(rows, p.meterRow("PRE", p.current.Input, p.held.Input, w), p.meterRow("POST", p.current.Output, p.held.Output, w))
	}
	side := "A"
	if p.pairs[p.page-delayPage].b {
		side = "B"
	}
	field := p.fxDisplay(f, p.controls.DelayTempo())
	if p.editNotice != "" {
		field = p.editNotice
	}
	next := "w Diff"
	if p.fxView == fxDiff {
		next = "w Edit"
	}
	rows = append(rows, accent.Render(ansi.Truncate("["+side+"] "+field, w, "…")))
	keys := next + "   a Switch   x Copy"
	if reason != "" {
		keys = reason
	} else if clip := p.warningLine(); clip != "" {
		keys = accent.Render(clip)
	}
	if len(rows)+2 <= p.height {
		rows = append(rows, keys)
	} else {
		// Six changes fill the smallest screen. Fold the keys into the heading.
		rows[1] = ansi.Truncate("FX A → B  "+keys, w, "…")
	}
	return append(rows, strong.Render(footer))
}
