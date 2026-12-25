package tui

import (
	"reflect"
	"slices"
	"strings"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

const unsavedLoadWarning = "Unsaved · Confirm before load"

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
	if port.tones.pending.hash != "" {
		port.tones.used(port.tones.pending)
		port.tones.pending = namChoice{}
	}
	if port.Notice != "" {
		p.saveNotice, port.Notice = port.Notice, ""
		p.muteReason = "Load"
		if strings.HasPrefix(p.saveNotice, "Open failed") {
			p.failureNotice(p.saveNotice)
		} else if strings.HasPrefix(p.saveNotice, "Loaded ") || strings.HasSuffix(p.saveNotice, " updated") {
			p.successNotice(p.saveNotice)
		}
	}
	// The stream opened. Consume the handoff even when the last stage
	// was removed, so a later load from dry never inherits stale edits.
	p.tone = port.toneNext
	port.toneNext, port.toneRollback = nil, nil
	if p.tone != nil {
		p.edits = p.tone.history
		p.pairs, p.fxPresetState = p.tone.edited.pairs, p.tone.presets
		if p.tone.leave {
			p.tone = nil
		}
	}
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
	base := &ampBaseline{memory: p.savedGainMemory(), input: p.input, output: p.output, edit: p.ampState().edit}
	if p.demoTick != nil {
		base.demo = p.demoSnapshot(p.demoSource)
		base.rig = &dsp.Rig{Blocks: p.demoBlocks()}
	} else {
		base.rig = p.ampSnapshot().Rig
	}
	p.baseline = base
}

type ampChanges struct {
	input, output, memory, pitch, fx, knobs, stages bool
}

func (p panel) ampUnsaved() bool {
	return p.changedControls() != (ampChanges{})
}

// Keep the header marker and the discard summary in sync.
func (p panel) changedControls() ampChanges {
	b := p.baseline
	if b == nil || p.demoTick != nil && !p.hasFXSource() {
		return ampChanges{}
	}
	changes := ampChanges{input: p.input != b.input, output: p.output != b.output, memory: p.savedGainMemory() != b.memory}
	if p.demoTick != nil {
		d := b.demo
		changes.fx = p.demoFX.WithDefaults() != d.fx.WithDefaults()
		changes.knobs = p.demoKnobs != d.knobs
		changes.stages = p.demoStages != d.stages || p.demoCab != d.cab || p.demoNoAmp != d.noAmp ||
			!p.demoNoAmp && p.demoIndex != d.index || p.demoPre != d.pre || !slices.Equal(p.demoPedals, d.pedals)
	} else {
		v := p.controls.Settings()
		changes.fx = v.FX.WithDefaults() != b.edit.FX.WithDefaults()
		changes.pitch = v.Pitch != b.edit.Pitch
		changes.knobs = v.Gate != b.edit.Gate || v.Master != b.edit.Master
		changes.stages = p.chainChanged || v.Blocks != b.edit.Blocks
	}
	return changes
}

// RestoreAmpEdits runs only when opening the replacement stream failed.
func (a *AmpPort) RestoreAmpEdits() {
	a.tones.pending = namChoice{}
	a.resume, a.rollback = a.rollback, nil
	a.toneNext, a.toneRollback = a.toneRollback, nil
}
