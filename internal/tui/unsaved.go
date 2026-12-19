package tui

import (
	"reflect"
	"slices"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

const unsavedLoadWarning = "Unsaved · Load discards edits"

// Only the TUI owns these values. Never retain the previous processor or its
// callbacks just to compare a sound after a stopped switch.
type ampBaseline struct {
	input, output int
	memory        config.GainMemory
	edit          dsp.Edit
	rig           *dsp.Rig
	demo          demoSnapshot
}

func (p *panel) attachAmp(port *AmpPort) {
	p.amp = port
	if port == nil {
		return
	}
	if port.Notice != "" {
		p.saveNotice, port.Notice = port.Notice, ""
		p.muteReason = "Load"
	}
	// The stream opened. Consume the handoff even when the last stage
	// was removed, so a later load from dry never inherits stale edits.
	resume := port.resume
	port.resume, port.rollback = nil, nil
	if port.Disabled != "" || len(p.switchBlocks()) == 0 {
		return
	}
	p.baseline = resume
	if p.baseline == nil {
		p.markAmpClean()
		return
	}
	// A real chain is immutable for the lifetime of this panel. Apply the
	// same live settings to both sides so only topology and assets differ.
	p.chainChanged = !reflect.DeepEqual(p.ampSnapshot().Rig, p.snapshotRig(config.Preset{Rig: p.baseline.rig}).Rig)
}

func (p *panel) markAmpClean() {
	p.chainChanged = false
	base := &ampBaseline{memory: p.savedGainMemory(), input: p.input, output: p.output}
	if p.demoTick != nil {
		base.demo = p.demoSnapshot(p.demoSource)
	} else {
		base.rig = p.ampSnapshot().Rig
		base.edit = p.controls.Settings()
	}
	p.baseline = base
}

func (p panel) ampUnsaved() bool {
	b := p.baseline
	if b == nil {
		return false
	}
	gainsChanged := p.input != b.input || p.output != b.output || p.savedGainMemory() != b.memory
	if p.demoTick != nil {
		if p.demoNoAmp && p.demoCab == "" && len(p.demoPedals) == 0 {
			return false
		}
		d := b.demo
		return gainsChanged || p.demoKnobs != d.knobs ||
			p.demoStages != d.stages || p.demoCab != d.cab || p.demoNoAmp != d.noAmp ||
			!p.demoNoAmp && p.demoIndex != d.index || p.demoPre != d.pre || !slices.Equal(p.demoPedals, d.pedals)
	}
	return p.chainChanged || gainsChanged || p.controls.Settings() != b.edit
}

// RestoreAmpEdits runs only when opening the replacement stream failed.
func (a *AmpPort) RestoreAmpEdits() {
	a.resume, a.rollback = a.rollback, nil
}
