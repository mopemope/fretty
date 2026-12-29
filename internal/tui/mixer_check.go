package tui

import (
	"context"
	"fmt"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/riff"
	"github.com/mopemope/fretty/internal/toneplan"
)

type mixerCheck struct {
	cancel                    context.CancelFunc
	loading, right, di, bands bool
	bpm, index                int
	rows                      [4]toneplan.MixerCheck
	failure                   string
}

type mixerChecked struct {
	owner   *mixerCheck
	rows    [4]toneplan.MixerCheck
	failure string
}

func (b *browser) closeMixerCheck() {
	if b != nil && b.mixer != nil && b.mixer.check != nil {
		b.mixer.check.cancel()
		b.mixer.check = nil
	}
}

// The worker owns a cloned draft. Adoption only moves the mixer controls.
// The usual mixer Enter still commits one undoable change.
func (p panel) mixerCheckKey(key string, repeat bool) tea.Cmd {
	b := p.browser
	e := b.mixer
	if repeat && key != "up" && key != "down" {
		return nil
	}
	if v := e.check; v != nil {
		if v.loading && key != "esc" {
			return nil
		}
		switch key {
		case "esc":
			b.closeMixerCheck()
		case "b":
			if v.failure == "" {
				v.bands = !v.bands
			}
		case "up":
			v.index = max(0, v.index-1)
		case "down":
			v.index = min(len(v.rows)-1, v.index+1)
		case "enter":
			if v.failure == "" {
				e.mix = v.rows[v.index].Mix
				b.closeMixerCheck()
			}
		case "c", "d":
			b.closeMixerCheck()
			return p.mixerCheckKey(key, false)
		}
		return nil
	}
	parent := p.scanCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	v := &mixerCheck{cancel: cancel, loading: true, di: key == "d", right: e.right, bpm: p.controls.DelayTempo()}
	e.check = v
	if !p.muted && !b.session.Offline {
		v.loading, v.failure = false, "m Mute before checking"
		return nil
	}
	draft, mix, device := library.Clone(b.draft.Preset), e.mix, b.session.AutoNAMDBu
	return func() tea.Msg {
		defer cancel()
		msg := mixerChecked{owner: v}
		var dry []float32
		var id string
		var err error
		if v.di {
			id, dry, err = recording.SelectedDI("")
			if err != nil {
				msg.failure = "Run fretty recording select-di"
				return msg
			}
		} else {
			dry = riff.Extended()
		}
		msg.rows, err = toneplan.CheckMixer(ctx, draft, mix, v.right, dry, device, v.bpm)
		if err != nil {
			msg.failure = "Check Rig settings and assets"
		} else if v.di {
			if _, _, err := recording.SelectedDI(id); err != nil {
				msg.failure = "DI changed · select again"
			}
		}
		return msg
	}
}

func (v *mixerCheck) lines(title string, w int) []string {
	source, side := "Riff", "L"
	if v.di {
		source = "DI"
	}
	if v.right {
		side = "R"
	}
	lines := []string{title, fmt.Sprintf("Mono check · %s · 1x · %d BPM", source, v.bpm)}
	if v.loading {
		return append(lines, "Measuring four settings…", "Esc Cancel")
	}
	if v.failure != "" {
		return append(lines, v.failure, "c Riff  d Selected DI  Esc Back")
	}
	if v.bands {
		r := v.rows[v.index]
		lines[1] = fmt.Sprintf("Mono dB · %s · row %d/4", source, v.index+1)
		worst := r.MonoBands.Deepest()
		for i, b := range r.MonoBands {
			label := ""
			if i == worst && *b.DB <= -.05 {
				label = "  deepest"
			}
			line := fmt.Sprintf("%5d–%-5d Hz %7s%s", b.Low, b.High, takeValue(b.DB), label)
			lines = append(lines, ansi.Truncate(line, w, "…"))
		}
		lane := r.Mix.Left
		if v.right {
			lane = r.Mix.Right
		}
		flags := fmt.Sprintf("Align %t  Inv%s %t", r.Mix.AutoAlign, side, lane.Invert)
		return append(lines, flags, "↑↓ Pick  b Summary  Enter Use  Esc")
	}
	wide := w >= 54
	heading := "  Align Inv" + side + "   LUFS  Mono dB   Corr"
	if wide {
		heading += "   +L/R smp   Clips"
	}
	lines = append(lines, heading)
	on := func(flag bool) string {
		if flag {
			return "on"
		}
		return "off"
	}
	for i, r := range v.rows {
		inv := r.Mix.Left.Invert
		if v.right {
			inv = r.Mix.Right.Invert
		}
		cursor := " "
		if v.index == i {
			cursor = "›"
		}
		corr := "—"
		if r.Correlation != nil {
			corr = fmt.Sprintf("%+.2f", *r.Correlation)
		}
		line := fmt.Sprintf("%s %4s  %4s %6s %7s %6s", cursor, on(r.Mix.AutoAlign), on(inv), takeValue(r.LUFS), takeValue(r.MonoDB()), corr)
		if wide {
			line += fmt.Sprintf(" %9s %7d", fmt.Sprintf("%d/%d", r.Added[0], r.Added[1]), r.Left.Clips+r.Right.Clips)
		}
		lines = append(lines, ansi.Truncate(line, w, "…"))
	}
	r := v.rows[v.index]
	info := fmt.Sprintf("+L/R %d/%d smp · clips %d", r.Added[0], r.Added[1], r.Left.Clips+r.Right.Clips)
	switch {
	case r.Mix.AutoAlign && !r.Mix.ShouldAlign():
		info += " · Delay/Solo first"
	case r.Correlation == nil:
		info += " · silent side"
	case r.MonoRMS == 0:
		info += " · mono null"
	}
	lines = append(lines, ansi.Truncate(info, w, "…"), "↑↓ Pick  c Riff  d Selected DI", "b Bands  Enter Use  Esc Back")
	return lines
}
