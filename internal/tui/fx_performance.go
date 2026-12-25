package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mopemope/fretty/internal/dsp"
)

// Tap a quarter note. Free time belongs to the Rig, synced time to Rhythm.
func (p *panel) tapDelay(now time.Time) {
	bpm := p.delayTaps.tap(now)
	if bpm == 0 {
		if len(p.delayTaps.taps) == 1 {
			p.editNotice = "Tap T again · 40–240 BPM"
		}
		return
	}
	v := p.stageSettings()
	if v.FX.Delay.Sync != "" {
		p.click.BPM = bpm
		p.syncRhythm()
		p.editNotice = fmt.Sprintf("Tap · Rhythm %d BPM · Sync %s", bpm, v.FX.Delay.Sync)
		return
	}
	taps := p.delayTaps.taps
	ms := int(math.Round(float64(now.Sub(taps[0])) / float64(time.Millisecond) / float64(len(taps)-1)))
	v.FX.Delay = v.FX.WithDefaults().Delay
	v.FX.Delay.TimeMS = max(60000/dsp.MaxBPM, min(60000/dsp.MinBPM, ms))
	if p.applyFX(v, p.pairs[p.page-delayPage]) {
		p.editNotice = fmt.Sprintf("Tap · %d ms · %d BPM", v.FX.Delay.TimeMS, bpm)
	}
}

// Publish the sound before changing the A/B state. Both form one undo step.
func (p *panel) applyFX(v dsp.Edit, pair fxPair) bool {
	before := p.ampState()
	if before.edit.FX.WithDefaults() != v.FX.WithDefaults() {
		if p.demoTick != nil {
			if v.FX.Validate() != nil {
				p.editNotice = "Invalid FX · unchanged"
				return false
			}
			p.demoFX = v.FX
		} else if err := p.controls.UpdateLiveEffects(v); err != nil {
			p.editNotice = effectNotice(err, "FX unchanged")
			return false
		}
	}
	p.pairs[p.page-delayPage] = pair
	p.remember(before)
	return true
}

func (p panel) reductionLine(w int) string {
	label := "GAIN REDUCTION"
	switch {
	case !p.stageSettings().FX.Compressor.Enabled:
		return label + "   OFF"
	case p.demoTick != nil:
		return label + "   Demo · dry meters"
	case p.muted:
		return label + "   Muted"
	case p.controls.Bypassed():
		return label + "   Bypassed"
	}
	n := min(48, w-len(label)-14)
	filled := min(n, int(math.Round(p.reductionDB*float64(n)/24)))
	return fmt.Sprintf("%s  %s%s  %5.1f dB", label, strings.Repeat("━", filled), strings.Repeat("─", n-filled), p.reductionDB)
}
