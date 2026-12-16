package tui

import (
	"fmt"
	"math"
	"strings"
)

// The bar tracks the latest interval. The number and warning keep the
// highest sample since reset, so a single pick attack remains readable.
func meterRow(label string, current, held float32, width int) string {
	prefix := fmt.Sprintf("  %-4s ", label)
	hold := ""
	if width >= 48 {
		prefix += "   "
		hold = "MAX "
	}
	n := width - len(prefix) - len(hold) - 17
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
	return fmt.Sprintf("%s%s %s%6s dBFS%s", prefix, bar, hold, value, warning)
}
