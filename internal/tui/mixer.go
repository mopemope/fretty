package tui

import (
	"fmt"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

type mixerEditor struct {
	check *mixerCheck
	mix   dsp.Mixer
	row   int
	right bool
	reset bool
}

const (
	mixPan = iota
	mixDelay
	mixSolo
	mixInvert
	mixBalance
	mixSpread
	mixAlign
)

func (b *browser) canOpenMixer() bool {
	r := b.draft.Preset.Rig
	split, err := r.SplitIndex()
	return err == nil && split < len(r.Blocks)
}

func (b *browser) openMixer() {
	if !b.canOpenMixer() {
		b.status = "Check L/R branches"
		return
	}
	r := b.draft.Preset.Rig
	m := dsp.DefaultMixer()
	if r.Mixer != nil {
		m = *r.Mixer
	}
	b.mixer = &mixerEditor{mix: m}
}

func (b *browser) mixerKey(key string, repeat bool) {
	e := b.mixer
	if repeat && key != "up" && key != "down" && key != "left" && key != "right" && key != "+" && key != "-" {
		return
	}
	switch key {
	case "esc":
		b.mixer = nil
	case "enter":
		b.mixer = nil
		old := b.draft.Preset.Rig.Mixer
		// Preserve an explicitly configured default mixer on an unchanged
		// Enter, but allow 0 to remove it just like any other mixer.
		if e.mix == dsp.DefaultMixer() {
			if old == nil || (*old == e.mix && !e.reset) {
				return
			}
		} else if old != nil && *old == e.mix {
			return
		}
		q := library.Clone(b.draft.Preset)
		q.Rig.Mixer = nil
		if e.mix != dsp.DefaultMixer() {
			q.Rig.Mixer = new(e.mix)
		}
		b.draft.Change(q)
	case "0":
		e.reset = true
		e.mix = dsp.DefaultMixer()
	case "tab":
		e.right = !e.right
	case "up":
		e.row = max(0, e.row-1)
	case "down":
		e.row = min(mixAlign, e.row+1)
	case "left", "right", "-", "+":
		e.adjust(key == "right" || key == "+", key == "+" || key == "-")
	}
}

func (e *mixerEditor) adjust(increase, coarse bool) {
	lane := &e.mix.Left
	if e.right {
		lane = &e.mix.Right
	}
	step := 1
	if coarse {
		step = 10
		if e.row == mixDelay {
			step = 48
		}
	}
	if !increase {
		step = -step
	}
	percent := func(v int) int { return min(100, max(-100, v+step)) }
	switch e.row {
	case mixPan:
		lane.Pan = percent(lane.Pan)
	case mixDelay:
		lane.DelaySamples = min(dsp.MaxLaneDelay, max(0, lane.DelaySamples+step))
	case mixSolo:
		lane.Solo = increase
	case mixInvert:
		lane.Invert = increase
	case mixBalance:
		e.mix.Balance = percent(e.mix.Balance)
	case mixSpread:
		e.mix.Spread = percent(e.mix.Spread)
	case mixAlign:
		e.mix.AutoAlign = increase
	}
}

func (e *mixerEditor) lines(title string) []string {
	on := func(v bool) string {
		if v {
			return "ON"
		}
		return "off"
	}
	pair := func(name string, l, r any) string {
		if e.right {
			return fmt.Sprintf("%-9s  L %5v   [R %5v]", name, l, r)
		}
		return fmt.Sprintf("%-9s [L %5v]   R %5v", name, l, r)
	}
	l, r := e.mix.Left, e.mix.Right
	align := on(e.mix.AutoAlign)
	if e.mix.AutoAlign && !e.mix.ShouldAlign() {
		align += " (Delay/Solo first)"
	}
	lines := []string{title,
		pair("Pan", l.Pan, r.Pan),
		pair("Delay smp", l.DelaySamples, r.DelaySamples),
		pair("Solo", on(l.Solo), on(r.Solo)),
		pair("Invert", on(l.Invert), on(r.Invert)),
		fmt.Sprintf("Balance   %d", e.mix.Balance),
		fmt.Sprintf("Spread    %d", e.mix.Spread),
		"Auto Align " + align,
		"↑↓ Row Tab L/R ←→ Value +/- Coarse",
		"c Check d DI 0 Reset Enter OK Esc",
	}
	for i := 1; i <= mixAlign+1; i++ {
		if i == e.row+1 {
			lines[i] = "› " + lines[i]
		} else {
			lines[i] = "  " + lines[i]
		}
	}
	return lines
}
