package tui

import (
	"sync"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/mopemope/fretty/internal/toneplan"
)

const shareHelp = "y Share loaded AI · x Clear MCP edit"

type editShared struct {
	owner  *chooser
	order  *shareOrder
	seq    uint64
	status string
}

// Keep the last explicit action authoritative across chooser reopenings.
// Only workers take the mutex. The event loop never waits for storage.
type shareOrder struct {
	mu       sync.Mutex
	latest   atomic.Uint64
	clearing atomic.Bool
}

func (p panel) shareAI(clear bool) (tea.Model, tea.Cmd) {
	c := p.chooser
	if p.amp == nil {
		return p, nil
	}
	if p.amp.shares == nil {
		p.amp.shares = new(shareOrder)
	}
	order := p.amp.shares
	// Never supersede a pending revocation, even if the next share
	// would fail validation or publication.
	if order.clearing.Load() {
		c.status = "Clear pending · retry shortly"
		return p, nil
	}
	run := func(work func() string) tea.Cmd {
		seq := order.latest.Add(1)
		return func() tea.Msg {
			order.mu.Lock()
			defer order.mu.Unlock()
			if order.latest.Load() != seq {
				return nil
			}
			return editShared{c, order, seq, work()}
		}
	}
	if clear {
		order.clearing.Store(true)
		c.status = "Clearing…"
		return p, run(func() string {
			defer order.clearing.Store(false)
			if toneplan.ClearEdit() != nil {
				return "Cannot clear edit"
			}
			return "MCP edit cleared"
		})
	}
	if p.amp.AI == nil || p.rig == nil || p.controls.Bypassed() {
		c.status = "Load an AI sound · turn bypass off"
		return p, nil
	}
	ai := p.amp.AI
	i := ai.Slot
	if i < 0 || i >= len(ai.plans) || i >= len(ai.Presets) || !sameAssets(p.rigSource, ai.Presets[i]) {
		c.status = "AI assets changed · reload"
		return p, nil
	}
	if p.input != ai.input || p.output != ai.output {
		c.status = "Restore input/output trims to share"
		return p, nil
	}
	base, original, current := ai.plans[i], ai.baseline, p.controls.Settings()
	amp := current.Blocks[0]
	if p.amp.Audio.AutoNAMDBu != nil && (amp.InDB == 0) != (amp.InDB+amp.AmpGain.DB == 0) {
		c.status = "Gain would switch Auto NAM trim"
		return p, nil
	}
	c.status = "Sharing loaded controls…"
	return p, run(func() string {
		id, err := toneplan.ShareEdit(base, original, current)
		if err != nil {
			return err.Error()
		}
		return "edit_id " + id + " · 30 min"
	})
}
