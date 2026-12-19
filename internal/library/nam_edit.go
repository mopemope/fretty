package library

import (
	"errors"
	"slices"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

// IsAmp reports whether a stage can serve as an amp on the main panel.
func IsAmp(b dsp.Block) bool {
	if b.Kind != "nam" {
		return false
	}
	switch b.Role {
	case "", "unknown", "amp_head", "amp_cab", "preamp", "power_amp":
		return true
	}
	return false
}

// AmpTargets includes unclassified NAMs, as for standalone captures saved as Rigs.
func AmpTargets(blocks []dsp.Block) []int {
	var targets []int
	for i, b := range blocks {
		if IsAmp(b) {
			targets = append(targets, i)
		}
	}
	return targets
}

// Keep stage controls and routing. Size, credits and hash belong to the capture.
func replaceNAM(old dsp.Block, e Entry, role string) dsp.Block {
	b := e.Block(old.ID)
	b.Role, b.Branch = role, old.Branch
	b.Mix, b.Bypass, b.EQ, b.InDB, b.OutDB = old.Mix, old.Bypass, old.EQ, old.InDB, old.OutDB
	b.Normalize, b.Calibrate, b.SendCalibrated = old.Normalize, old.Calibrate, old.SendCalibrated
	return b
}

// PrepareAmpEdit changes only the selected amp on a private Rig snapshot.
func PrepareAmpEdit(p config.Preset, index int, e Entry) (*Ready, error) {
	if p.Rig == nil || index < 0 || index >= len(p.Rig.Blocks) || !IsAmp(p.Rig.Blocks[index]) {
		return nil, errors.New("Select an amp stage")
	}
	if e.Kind != "nam" || e.Path == "" {
		return nil, errors.New("Select an amp NAM")
	}
	p = Clone(p)
	old := p.Rig.Blocks[index]
	if old.File != e.Path || old.SHA256 != e.Hash {
		// The previous capture's head/cab classification may no longer apply.
		p.Rig.Blocks[index] = replaceNAM(old, e, "unknown")
	}
	return Prepare(p)
}

// PedalTargets returns the first amp and the explicitly classified pedals
// feeding it. An unclassified standalone capture is an amp, never a pedal.
func PedalTargets(blocks []dsp.Block) (int, []int) {
	for i, amp := range blocks {
		if !IsAmp(amp) {
			continue
		}
		var targets []int
		for j, b := range blocks[:i] {
			if b.Kind == "nam" && b.Role == "pedal" && (b.Branch == "" || b.Branch == amp.Branch || amp.Branch == "post") {
				targets = append(targets, j)
			}
		}
		return i, targets
	}
	return -1, nil
}

// PreparePedalEdit inserts immediately before the amp or edits one existing
// pedal. Size and credits belong to the capture, not the stage.
func PreparePedalEdit(p config.Preset, index int, e Entry) (*Ready, error) {
	if p.Rig == nil {
		return nil, errors.New("Rig required")
	}
	p = Clone(p)
	blocks := p.Rig.Blocks
	amp, targets := PedalTargets(blocks)
	if amp < 0 || (index != -1 && !slices.Contains(targets, index)) || (index == -1 && len(targets) > 0) {
		return nil, errors.New("Select a pre-amp pedal stage")
	}
	if e.Path == "" {
		if index < 0 {
			return nil, errors.New("No pedal to remove")
		}
		p.Rig.Blocks = slices.Delete(blocks, index, index+1)
	} else {
		if e.Kind != "nam" {
			return nil, errors.New("Select a pedal NAM")
		}
		if index < 0 {
			if len(blocks) >= 8 {
				return nil, errors.New("Maximum of 8 stages")
			}
			b := e.Block(newID(blocks))
			b.Role, b.Branch = "pedal", blocks[amp].Branch
			p.Rig.Blocks = slices.Insert(blocks, amp, b)
		} else {
			blocks[index] = replaceNAM(blocks[index], e, "pedal")
		}
	}
	return Prepare(p)
}
