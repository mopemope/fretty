package library

import (
	"errors"
	"slices"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

// PedalTargets returns the first amp and the explicitly classified pedals
// feeding it. An unclassified standalone capture is an amp, never a pedal.
func PedalTargets(blocks []dsp.Block) (int, []int) {
	for i, amp := range blocks {
		if amp.Kind != "nam" {
			continue
		}
		switch amp.Role {
		case "", "unknown", "amp_head", "amp_cab", "preamp", "power_amp":
		default:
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
		b := e.Block(newID(blocks))
		b.Role = "pedal"
		if index < 0 {
			if len(blocks) >= 8 {
				return nil, errors.New("Maximum of 8 stages")
			}
			b.Branch = blocks[amp].Branch
			p.Rig.Blocks = slices.Insert(blocks, amp, b)
		} else {
			old := blocks[index]
			b.ID, b.Branch = old.ID, old.Branch
			b.Mix, b.Bypass, b.EQ, b.InDB, b.OutDB = old.Mix, old.Bypass, old.EQ, old.InDB, old.OutDB
			b.Normalize, b.Calibrate, b.SendCalibrated = old.Normalize, old.Calibrate, old.SendCalibrated
			blocks[index] = b
		}
	}
	return Prepare(p)
}
