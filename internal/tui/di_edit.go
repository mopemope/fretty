package tui

import (
	"context"
	"fmt"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/toneplan"
)

// Dry and the published stereo tracks are immutable. Only playback writes
// Frame while running. The UI increments Generation on every mute to rewind.
type DILoop struct {
	Dry        []float32
	Generation atomic.Uint64
	Frame      atomic.Uint32
	Preview    atomic.Pointer[DIComparison]
}

type DIComparison struct {
	Tracks [2][2][]float32
	Second atomic.Bool
	label  string
	levels []string
}

func (p panel) diLoop() *DILoop {
	if p.amp == nil {
		return nil
	}
	return p.amp.DI
}

func (d *DILoop) label() string {
	return fmt.Sprintf("DI %.2f/%.2fs -18dB", float64(d.Frame.Load())/48000, float64(len(d.Dry))/48000)
}

type diReady struct {
	owner   *toneCompare
	preview *DIComparison
	err     error
}

// Render both snapshots off the callback. B's live processor, history and
// saved gain memories stay in the editor even while the user listens to A.
func (p panel) prepareDI(di *DILoop) (tea.Model, tea.Cmd) {
	rigs := [2]config.Preset{p.savedTone(), p.ampSnapshot()}
	device, bpm := p.amp.Audio.AutoNAMDBu, p.controls.DelayTempo()
	parent := p.scanCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	owner := p.tone
	owner.loading, owner.cancel = true, cancel
	return p, func() tea.Msg {
		defer cancel()
		preview := new(DIComparison)
		loops, err := toneplan.RenderEdits(ctx, rigs, di.Dry, device, bpm)
		if err != nil {
			return diReady{owner: owner, err: err}
		}
		rows := [2]toneplan.Comparison{loops[0].Row, loops[1].Row}
		preview.Tracks = [2][2][]float32{loops[0].Audio, loops[1].Audio}
		preview.levels = []string{fmt.Sprintf("Before trim · 1× · %d BPM · monitor -18dB", bpm),
			takeLevel("A", rows[0].Measurement), takeLevel("B", rows[1].Measurement)}
		if d := rows[1].Relative; d != nil {
			preview.levels = append(preview.levels, fmt.Sprintf("B vs A · Low/Mid/High %s / %s / %s dB", takeValue(d.Low), takeValue(d.Mid), takeValue(d.High)))
		}
		match := rows[0].LUFS != nil && rows[1].LUFS != nil
		common, trims, err := toneplan.TrimLoops(preview.Tracks, rows, match)
		if match {
			preview.label = fmt.Sprintf("LUFS match · A %+.1f B %+.1f dB", trims[0], trims[1])
		} else {
			preview.label = fmt.Sprintf("No LUFS · both %+.1f dB", common)
		}
		return diReady{owner, preview, err}
	}
}

func (p panel) finishDI(msg diReady) (tea.Model, tea.Cmd) {
	if p.tone == nil || msg.owner != p.tone || !p.tone.loading {
		return p, nil
	}
	if msg.err != nil {
		p.tone = nil
		p.failureNotice("DI render failed · edits kept")
		return p, nil
	}
	p.tone.loading, p.tone.onA = false, true
	p.tone.levels = msg.preview.levels
	p.diLoop().Preview.Store(msg.preview)
	p.clearPeaks()
	return p, nil
}
