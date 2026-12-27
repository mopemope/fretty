package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/tuner"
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

func TestLiveWarnings(t *testing.T) {
	screens := []struct {
		key    rune
		header string
	}{
		{0, "FRETTY  Amp"}, {tea.KeyF12, "PLAY RIG"}, {tea.KeyF1, "Go to"}, {'?', "Help / Amp"},
		{tea.KeyF10, "RHYTHM"}, {tea.KeyF6, "Scenes"}, {tea.KeyF11, "Rig slots"}, {'g', "Library Live"},
		{'k', "COMMANDS"}, {'G', "SETTINGS"}, {'t', "TUNER / DRY"}, {'o', "Tones"},
		{'=', "VALUE"}, {'p', "Practice"}, {tea.KeyF5, "Digital Delay"},
	}
	for _, screen := range screens {
		t.Run(screen.header, func(t *testing.T) {
			key := screen.key
			p, _ := practiceScreen(t)
			p.latest = func() tuner.Reading { return tuner.Reading{} }
			p.width, p.height = 80, 24
			if key == 'p' {
				openPracticeWAV(t, &p, practiceWAV(t, 48000))
			}
			sendLibrary(&p, 'u')
			switch key {
			case 0, 'p':
			case 'k':
				sendHistoryKey(&p, 'k')
			case 'G':
				sendHistoryKey(&p, 'g')
			case 'g':
				showKeys(&p, 'k', 'g')
			default:
				sendLibrary(&p, key)
			}
			panelView(t, p, screen.header, "Live")
			for _, size := range [][2]int{{38, 10}, {48, 14}, {80, 24}, {99, 28}, {100, 28}, {112, 28}, {140, 36}} {
				p.width, p.height = size[0], size[1]
				p.held = dsp.Peaks{Output: .99999994, RhythmLimited: true}
				view := panelView(t, p, "Mix limited")
				if strings.Contains(view, "CLIP") {
					t.Fatalf("limiter mislabeled as clip, key %d\n%s", key, view)
				}
				p.held.Input = 1
				panelView(t, p, "CLIP", "PRE")
				p.held.Input, p.held.Output = 0, 1
				panelView(t, p, "CLIP", "POST")
				p.clearPeaks()
				if view = panelView(t, p); strings.Contains(view, "CLIP") || strings.Contains(view, "Mix limited") {
					t.Fatal("warning survived reset", view)
				}
			}
		})
	}
}
