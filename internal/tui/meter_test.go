package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestMeterZones(t *testing.T) {
	for _, tc := range []struct {
		level float32
		tint  string
	}{{.01, "36"}, {.5, "32"}, {.51, "1;33"}, {.9999, "1;33"}, {1, "1;31"}} {
		for _, n := range []int{6, 12, 28, 60} {
			bar := meterBar(n, tc.level, tc.level)
			if !strings.Contains(bar, "\x1b["+tc.tint+"m█") || ansi.StringWidth(bar) != n || strings.Contains(bar, "▎") {
				t.Fatal(n, tc, bar)
			}
			if tc.level < 1 && strings.Contains(bar, "1;31m") {
				t.Fatal("false clip", bar)
			}
		}
	}
}

func TestMeterPeakMarker(t *testing.T) {
	// -30 dB is half the scale. A held clip stays visible after decay.
	bar := meterBar(10, .03162278, 1)
	if ansi.Strip(bar) != "█████░░░░▎" || !strings.Contains(bar, "\x1b[1;31m▎") {
		t.Fatal(bar)
	}
	if got := ansi.Strip(meterBar(10, 0, .1)); got != "░░░░░░▎░░░" {
		t.Fatal(got)
	}
	if got := ansi.Strip(meterBar(10, 0, 0)); got != "░░░░░░░░░░" {
		t.Fatal(got)
	}
	for w := 36; w <= 139; w++ {
		for _, label := range []string{"PRE", "POST", "MIX"} {
			row := panel{}.meterRow(label, .25, 1, w)
			if ansi.StringWidth(row) > w || !strings.HasSuffix(ansi.Strip(row), "dBFS CLIP") {
				t.Fatal(w, row)
			}
		}
	}
}
