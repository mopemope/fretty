package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestFXLevelDisplay(t *testing.T) {
	f := dsp.FX{}.WithDefaults()
	f.Delay.Enabled, f.Compressor.Enabled, f.Chorus.Enabled = true, true, true
	f.Delay.Mix, f.Delay.TimeMS = .5, 100
	f.Compressor.Threshold, f.Compressor.Makeup = 0, 6
	f.Chorus.Mix = 0
	rig := &dsp.Rig{FX: f, Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Bypass: true, Mix: 1}}}
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	p := newPanel(&m.Controls, "test", config.Preset{Rig: rig})
	p.width, p.height = 80, 24
	showKeys(&p, tea.KeyF5, 'u')
	signal := func() {
		var x [64]float32
		x[0] = -.5
		if !m.Process(x[:], x[:]) {
			t.Fatal("fault")
		}
	}
	signal()
	applyPackMessage(&p, meterTick{})
	for _, size := range [][2]int{{38, 10}, {39, 11}, {62, 16}, {80, 24}, {100, 30}, {140, 44}} {
		p.width, p.height = size[0], size[1]
		for i := range 3 {
			showKeys(&p, '1'+rune(i))
			view := panelView(t, p, "FX IN", "OUT", "dBFS", "PRE", "POST")
			if i != 2 && (!strings.Contains(view, "-6.0") || !strings.Contains(view, "<0.0")) {
				t.Fatal(view)
			}
			if p.width == 62 && i == 0 {
				panelView(t, p, "DLY ON", "CMP ON", "CHO ON")
			}
			if p.width >= 100 {
				panelView(t, p, "-6.0→<0.0", "<0.0→-6.0", "█")
			}
		}
	}
	if p.fxPeaks.FXPeaks == (dsp.FXPeaks{}) {
		t.Fatal("not metered")
	}
	signal()
	showKeys(&p, 'r')
	applyPackMessage(&p, meterTick{})
	if p.fxPeaks.FXPeaks != (dsp.FXPeaks{}) {
		t.Fatal("clear retained peaks")
	}
	signal()
	applyPackMessage(&p, meterTick{})
	showKeys(&p, 'b')
	if strings.Contains(panelView(t, p), "FX IN") {
		t.Fatal("bypassed")
	}
	applyPackMessage(&p, meterTick{})
	showKeys(&p, 'b')
	signal()
	applyPackMessage(&p, meterTick{})
	if p.fxPeaks.Compressor.Input == 0 {
		t.Fatal("lost first peak after bypass")
	}
	showKeys(&p, 'm')
	if p.fxPeaks.FXPeaks != (dsp.FXPeaks{}) || strings.Contains(panelView(t, p), "FX IN") {
		t.Fatal("mute retained peaks")
	}
	showKeys(&p, 'u', tea.KeySpace)
	if strings.Contains(panelView(t, p), "FX IN") {
		t.Fatal("disabled")
	}
	old, _ := testLibrary(t)
	old.browser.pending.fade = &library.Fade{Mono: m}
	old.browser.poll = func() (bool, bool) { return false, false }
	signal()
	applyPackMessage(&old, meterTick{})
	if m.TakeFXPeaks().FXPeaks != (dsp.FXPeaks{}) {
		t.Fatal("warmup interval survived tick")
	}
}
