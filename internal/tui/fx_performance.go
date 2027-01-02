package tui

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/mopemope/fretty/internal/dsp"
)

func (p panel) canSwitchLiveFX() bool {
	return p.page == 0 && !p.stageMix.active && p.knob == 0 && p.canEditFX() && !p.controls.Bypassed()
}

// Leave the editor closed during a take. Use the same one-page defaults,
// gain confirmation and undo snapshots as the FX editor.
func (p *panel) switchLiveFX(key string) {
	i := int(key[len(key)-1] - '1')
	p.switchFX(i, key, fmt.Sprintf("Alt+%d", i+1))
}

func (p *panel) switchFX(i int, key, shortcut string) {
	before := p.ampState()
	after := before
	f := &after.edit.FX
	enabled := fxEnabled(*f)
	step := 1
	if enabled[i] {
		step = -1
	}
	label := editor{page: delayPage + i}.fxParameter(f, step)
	if !p.muted && !p.edits.confirmGain(key, shortcut, before.raisesGain(&after)) {
		if i == drivePage-delayPage {
			switch shortcut {
			case "left":
				shortcut = "←"
			case "right":
				shortcut = "→"
			case "space", " ":
				shortcut = "Space"
			}
			p.edits.notice = shortcut + " again · " + label + " (2s)"
		}
		return
	}
	if p.applyFXAt(after.edit, i, p.pairs[i]) {
		p.fxNotice(label)
	}
}

func (p *panel) fxNotice(msg string) {
	if p.page == 0 {
		p.edits.notice = msg
		p.edits.until = time.Now().Add(2 * time.Second)
	} else {
		p.editNotice = msg
	}
}

// Tap a quarter note. Free time belongs to the Rig, synced time to Rhythm.
func (p *panel) tapDelay(now time.Time) {
	bpm := p.delayTaps.tap(now)
	if bpm == 0 {
		if len(p.delayTaps.taps) == 1 {
			p.fxNotice("Tap T again · 40–240 BPM")
		}
		return
	}
	v := p.stageSettings()
	if v.FX.Delay.Sync != "" {
		p.click.BPM = bpm
		p.syncRhythm()
		p.fxNotice(fmt.Sprintf("Tap · Rhythm %d BPM · Sync %s", bpm, v.FX.Delay.Sync))
		return
	}
	taps := p.delayTaps.taps
	ms := int(math.Round(float64(now.Sub(taps[0])) / float64(time.Millisecond) / float64(len(taps)-1)))
	v.FX.Delay = v.FX.WithDefaults().Delay
	v.FX.Delay.TimeMS = max(60000/dsp.MaxBPM, min(60000/dsp.MinBPM, ms))
	if p.applyFXAt(v, 0, p.pairs[0]) {
		p.fxNotice(fmt.Sprintf("Tap · %d ms · %d BPM", v.FX.Delay.TimeMS, bpm))
	}
}

// Publish the sound before changing the A/B state. Both form one undo step.
func (p *panel) applyFX(v dsp.Edit, pair fxPair) bool {
	return p.applyFXAt(v, p.page-delayPage, pair)
}

func (p *panel) applyFXAt(v dsp.Edit, index int, pair fxPair) bool {
	before := p.ampState()
	if before.edit.FX.WithDefaults() != v.FX.WithDefaults() && !p.publishFX(v) {
		return false
	}
	p.pairs[index] = pair
	p.remember(before)
	return true
}

func (p *panel) publishFX(v dsp.Edit) bool {
	if p.stageSettings().FX != v.FX {
		if p.demoTick != nil {
			if v.FX.Validate() != nil {
				p.fxNotice("Invalid FX · unchanged")
				return false
			}
			p.demoFX = v.FX
		} else if err := p.controls.UpdateLiveEffects(v); err != nil {
			p.fxNotice(effectNotice(err, "FX unchanged"))
			return false
		}
	}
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
