package tui

import (
	"math"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestFXGraphs(t *testing.T) {
	c := dsp.Compressor{Threshold: -20, Ratio: 4, Makeup: 3}
	for in, want := range map[float64]float64{-40: -37, -20: -17, 0: -12} {
		if got := compressorDB(c, in); got != want {
			t.Fatalf("input %g gave %g, want %g", in, got, want)
		}
	}
	p := newDemo()
	p.width, p.height = 38, 10
	p.demoFX = dsp.FX{}.WithDefaults()
	p.demoFX.Delay.Sync = "1/8."
	p.controls.SetDelayTempo(100)
	showKeys(&p, tea.KeyF5, 'w')
	panelView(t, p, "REPEATS", "450.0 ms", "3600.0 ms")
	if math.Abs(repeatLevel(p.demoFX.Delay, 3)-.0225) > 1e-6 {
		t.Fatal("wrong third echo")
	}
	p.demoFX.Delay.Mix = 0
	if strings.ContainsAny(panelView(t, p), "⣿⣀⣤⣶") {
		t.Fatal("visible echoes with zero mix")
	}
	showKeys(&p, tea.KeyF5, 'w')
	panelView(t, p, "CURVE", "-18 dB", "4:1")
	showKeys(&p, tea.KeyF5, 'w')
	panelView(t, p, "LFO", "±3.20 ms")
	p.demoFX.Chorus.Rate = .1
	p.demoFX.Chorus.Depth = 0
	panelView(t, p, "10.00 s", "±0.00 ms", "⠉⠉⠉")
}

func TestFXVisualSizes(t *testing.T) {
	for _, size := range [][2]int{{38, 10}, {60, 16}, {80, 24}, {100, 28}, {120, 32}, {140, 44}} {
		p := newDemo()
		p.width, p.height = size[0], size[1]
		for _, title := range []string{"REPEATS", "CURVE", "LFO"} {
			showKeys(&p, tea.KeyF5)
			if p.width == 80 {
				panelView(t, p, title)
			}
			before := p.ampState()
			showKeys(&p, 'w')
			applyPackMessage(&p, tea.KeyPressMsg{Code: 'w', IsRepeat: true})
			panelView(t, p, title, "w Diff")
			showKeys(&p, 'w')
			panelView(t, p, "FX A → B", "Start B", "w Edit")
			showKeys(&p, 'w')
			if p.fxView != fxNormal || p.ampState() != before {
				t.Fatal("view cycle changed settings")
			}
		}
	}
}

func TestFXVisualComparison(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, 'f', tea.KeyRight, '2', tea.KeyEnter, 'a', 'w', 'w')
	panelView(t, p, "A and B match")
	showKeys(&p, tea.KeyDown, tea.KeyDown, tea.KeyRight)
	panelView(t, p, "380 ms → 381 ms", "[B]")
	showKeys(&p, 'a')
	panelView(t, p, "380 ms → 381 ms", "[A]")
	showKeys(&p, tea.KeyEsc)
	if p.fxView != fxNormal || p.page != delayPage {
		t.Fatal("Esc skipped editor")
	}
	showKeys(&p, tea.KeyEsc)
	if p.page != 0 {
		t.Fatal("Esc did not return to Amp")
	}

	p = newDemo()
	p.width, p.height = 38, 10
	showKeys(&p, tea.KeyF5, 'a')
	p.demoFX.Delay = dsp.Delay{Enabled: true, TimeMS: 401, Sync: "1/8.", Feedback: .5, Mix: .4, Pre: true}
	showKeys(&p, 'w', 'w')
	panelView(t, p, "FX A → B", "w Edit", "Delay", "Sync", "Manual time", "Feedback", "Mix", "Position", "q Quit")
	p.demoFX.Delay.KeepDry, p.demoFX.Delay.Trails = true, true
	panelView(t, p, "Delay 0→1", "Keep Dry 0→1", "Trails 0→1", "Position", "Feedback", "Mix", "Sync", "Manual time", "q Quit")
	p.muteReason = "Window too small"
	panelView(t, p, "Window too small", "Position")
	p.muteReason = ""
	p.held.Output = 1
	panelView(t, p, "POST: lower", "Position", "q Quit")
}
