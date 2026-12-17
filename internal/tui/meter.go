package tui

import (
	"fmt"
	"math"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// The bar tracks the latest interval. The number and warning keep the
// highest sample since reset, so a single pick attack remains readable.
func meterRow(label string, current, held float32, width int) string {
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
	db := 20 * math.Log10(float64(current))
	filled := int(math.Round(float64(n) * max(0, min(1, (db+60)/60))))
	color := "\x1b[32m"
	if current >= 1 {
		color = "\x1b[1;31m"
	} else if db >= -6 {
		color = "\x1b[33m"
	}
	bar := color + strings.Repeat("█", filled) + "\x1b[2;37m" + strings.Repeat("░", n-filled) + "\x1b[0m"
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
		warning = " \x1b[1;31mCLIP\x1b[0m"
	}
	return fmt.Sprintf("%s%s MAX %6s dBFS%s", prefix, bar, value, warning)
}

func (p panel) clipHint() string {
	switch {
	// MIX can reach full scale after normalization. It must not mask POST.
	case p.held.Input >= 1 && p.comparison == nil:
		if p.demoTick != nil {
			return "PRE Demo input"
		}
		if p.height == 10 {
			return "PRE: lower interface gain"
		}
		return "PRE Clip: lower interface input"
	case p.held.Output >= 1:
		if !p.heldOutputWithEffects {
			return "POST: lower output"
		}
		return "POST: lower Rig/output"
	}
	return ""
}
