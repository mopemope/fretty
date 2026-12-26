package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/practice"
)

// The bar tracks the latest interval. The number and warning keep the
// highest sample since reset, so a single pick attack remains readable.
func meterCells(width int) int { return max(0, width-27-len(" MAX -897.1 dBFS CLIP")) }

func (p panel) meterRow(label string, current, held float32, width int) string {
	prefix := fmt.Sprintf("%-4s ", label)
	if width >= 52 {
		switch label {
		case "PRE":
			prefix += "Input     "
		case "POST":
			prefix += "Output    "
		case "MIX":
			prefix += "Pre-gain  "
		}
	}
	prefix += "NOW "
	// Reserve the full warning and the widest finite float32 dB value.
	n := max(0, width-ansi.StringWidth(prefix)-len(" MAX -897.1 dBFS CLIP"))
	if !p.display.simple && width >= 64 && label != "MIX" {
		now := "−∞"
		if current > 0 {
			now = fmt.Sprintf("%.1f", 20*math.Log10(float64(current)))
		}
		prefix += now + strings.Repeat(" ", 8-ansi.StringWidth(now))
		n = meterCells(width)
	}
	bar := meterBar(n, current, held)
	value := "−∞"
	if held > 0 {
		peak := 20 * math.Log10(float64(held))
		value = fmt.Sprintf("%.1f", peak)
		if peak < 0 && peak > -.05 {
			value = "<0.0"
		}
	}
	warning := ""
	if held >= 1 {
		warning = " \x1b[1;37;41mCLIP\x1b[0m"
	}
	if held > current && held > 0 && width >= 52 {
		value = "\x1b[1m" + fmt.Sprintf("%6s", value) + "\x1b[0m"
	}
	return fmt.Sprintf("%s%s MAX %6s dBFS%s", prefix, bar, value, warning)
}

// Keep the -60..0 dBFS scale and hold the peak in the unlit part of
// the bar. A full last cell alone cannot distinguish -0.01 dB from clip.
func meterBar(n int, current, held float32) string {
	cells := func(db float64) int {
		return int(math.Round(float64(n) * max(0, min(1, (db+60)/60))))
	}
	db := 20 * math.Log10(float64(current))
	filled, peak := cells(db), cells(20*math.Log10(float64(held)))
	var bar strings.Builder
	bar.Grow(3*n + 64)
	pos := 0
	paint := func(end int, color, glyph string) {
		if end > pos {
			bar.WriteString(color)
			bar.WriteString(strings.Repeat(glyph, end-pos))
			pos = end
		}
	}
	// Cyan below -24 dB, green to -6 dB and amber near full scale.
	paint(min(filled, 3*n/5), "\x1b[36m", "█")
	green := filled
	if db >= -6 {
		green = min(max(0, filled-1), 9*n/10)
	}
	paint(green, "\x1b[32m", "█")
	hot := "\x1b[1;33m"
	if current >= 1 {
		hot = "\x1b[1;31m"
	}
	paint(filled, hot, "█")
	const empty = "\x1b[2;37m"
	if peak > filled {
		paint(peak-1, empty, "░")
		marker := "\x1b[1;35m"
		if held >= 1 {
			marker = "\x1b[1;31m"
		}
		paint(peak, marker, "▎")
	}
	paint(n, empty, "░")
	bar.WriteString("\x1b[0m")
	return bar.String()
}

// A limiter can hold the mix just below full scale. Only an actual
// PRE/POST peak gets a CLIP label, including on screens without meters.
type levelWarning struct {
	channel, when, advice string
}

func (p panel) levelWarning() levelWarning {
	switch {
	// MIX can reach full scale after normalization. It must not mask POST.
	case p.held.Input >= 1 && p.comparison == nil:
		v := levelWarning{"PRE", "held", "PRE: lower interface input"}
		if p.current.Input >= 1 {
			v.when = "now"
		}
		if p.demoTick != nil {
			v.advice = "PRE Demo input"
		} else if p.height == 10 {
			v.advice = "PRE: lower interface gain"
		}
		return v
	case p.held.Output >= 1:
		v := levelWarning{"POST", "held", "POST: lower output"}
		if p.current.Output >= 1 {
			v.when = "now"
		}
		if p.heldOutputWithEffects {
			v.advice = "POST: lower Rig/output"
		}
		return v
	case p.held.RhythmLimited:
		return levelWarning{advice: "Mix limited: lower rhythm"}
	}
	return levelWarning{}
}

func (p panel) clipHint() string { return p.levelWarning().advice }

func (p panel) warningLine() string {
	v := p.levelWarning()
	if v.channel != "" {
		return "CLIP " + v.advice
	}
	return v.advice
}

func (p panel) appendWarning(lines []string) []string {
	if warning := p.warningLine(); warning != "" {
		return append(lines, warning)
	}
	return lines
}

func (v levelWarning) short() string {
	if v.channel != "" {
		return "CLIP " + v.channel + " " + v.when
	}
	if v.advice != "" {
		return "Mix limited"
	}
	return ""
}

// Keep list positions stable as the warning appears or clears.
func (p panel) warningTitle(title string, w int) string {
	v := p.levelWarning()
	if warning := v.short(); warning != "" {
		if v.channel != "" && ansi.StringWidth(title)+2+len(warning) > w {
			warning = "CLIP " + v.channel
		}
		return ansi.Truncate(title, w-len(warning)-2, "…") + "  " + strong.Render(warning)
	}
	return title
}

func (p panel) practiceWarning(v practice.Status) string {
	warn := p.levelWarning().short()
	if v.Limited {
		limit := "LIMIT"
		if m := v.Mix; m.Frames > 0 {
			if m.LimitedFrames > 0 && m.LimitedFrames*10000 < m.Frames {
				limit += " <0.01%"
			} else {
				limit += fmt.Sprintf(" %.2f%%", 100*float64(m.LimitedFrames)/float64(m.Frames))
			}
		}
		if warn != "" {
			return strong.Render(warn + " · " + limit + "  ⇧X")
		}
		if v.Mix.Frames > 0 && v.Mix.LimitedFrames == 0 {
			return strong.Render(limit + " · earlier hit")
		}
		return strong.Render(limit + " · lower track/guitar")
	}
	if warn != "" {
		return strong.Render(warn + "  Shift+X Clear peaks")
	}
	return ""
}

func (p panel) levelAdvice() string {
	if clip := p.warningLine(); clip != "" {
		return strong.Render(clip + "  r Clear peaks")
	}
	if time.Now().Before(p.peaksClearedUntil) {
		return "Peaks cleared"
	}
	return "PRE before input gain · " + inputLevel(p.current.Input) + "   POST after output gain"
}

func inputLevel(peak float32) string {
	if peak == 0 {
		return "NO SIGNAL"
	}
	db := 20 * math.Log10(float64(peak))
	if db >= -6 {
		return "Hot"
	}
	if db >= -24 {
		return "OK"
	}
	return "Low"
}
