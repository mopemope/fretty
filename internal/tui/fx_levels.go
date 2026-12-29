package tui

import (
	"fmt"
	"math"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/dsp"
)

func (p *panel) clearFXPeaks() {
	p.controls.TakeFXPeaks()
	p.fxPeaks = dsp.FXReading{}
}

func (p panel) showFXLevels() bool {
	return p.demoTick == nil && !p.muted && !p.tuning() && !p.controls.Bypassed()
}

func (p panel) insertPeaks(page int) dsp.Peaks {
	v := p.fxPeaks.Current(p.controls)
	switch page {
	case delayPage:
		return v.Delay
	case compressorPage:
		return v.Compressor
	case drivePage:
		return v.Drive
	case tremoloPage:
		return v.Tremolo
	default:
		return v.Chorus
	}
}

func peakDB(v float32) string {
	if v <= 0 {
		return "−∞"
	}
	db := 20 * math.Log10(float64(v))
	if db < 0 && db > -.05 {
		return "<0.0"
	}
	return fmt.Sprintf("%.1f", db)
}

func (p panel) fxLevelLine(f dsp.FX, w int) string {
	enabled := fxEnabled(f)
	if !enabled[p.page-delayPage] || !p.showFXLevels() || p.meterModeChanged {
		return ""
	}
	pair := p.insertPeaks(p.page)
	in, out := peakDB(pair.Input), peakDB(pair.Output)
	const format = "FX IN %s%6s  OUT %s%6s dBFS"
	base := fmt.Sprintf(format, "", in, "", out)
	n := min(30, (w-ansi.StringWidth(base)-2)/2)
	if n < 3 || p.display.simple {
		return base
	}
	return fmt.Sprintf(format, meterBar(n, pair.Input, pair.Input)+" ", in, meterBar(n, pair.Output, pair.Output)+" ", out)
}
