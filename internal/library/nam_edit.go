package library

import (
	"errors"
	"slices"
	"strings"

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

// PrepareAmpEdit replaces the target, or inserts an amp after the leading
// pedals if the last amp was removed from the Rig.
func PrepareAmpEdit(p config.Preset, index int, e Entry) (*Ready, error) {
	if p.Rig == nil || index < -1 || index >= len(p.Rig.Blocks) || index >= 0 && !IsAmp(p.Rig.Blocks[index]) {
		return nil, errors.New("Select an amp stage")
	}
	if e.Kind != "nam" || e.Path == "" {
		return nil, errors.New("Select an amp NAM")
	}
	p = Clone(p)
	if index == -1 {
		blocks := p.Rig.Blocks
		if len(AmpTargets(blocks)) != 0 {
			return nil, errors.New("Select an amp stage")
		}
		if len(blocks) >= 8 {
			return nil, errors.New("Maximum of 8 stages")
		}
		pos := 0
		for pos < len(blocks) && blocks[pos].Role == "pedal" && blocks[pos].Branch == "" {
			pos++
		}
		b := e.Block(newID(blocks))
		b.Role = "unknown"
		p.Rig.Blocks = slices.Insert(blocks, pos, b)
		return Prepare(p)
	}
	old := p.Rig.Blocks[index]
	if old.File != e.Path || !strings.EqualFold(old.SHA256, e.Hash) {
		// The previous capture's head/cab classification may no longer apply.
		p.Rig.Blocks[index] = replaceNAM(old, e, "unknown")
	}
	return Prepare(p)
}

// PedalTargets includes the pedals feeding the first amp and its contiguous
// output pedals. Stop at a cabinet, another effect or a routing boundary.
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
		for j := i + 1; j < len(blocks); j++ {
			b := blocks[j]
			if b.Kind != "nam" || b.Role != "pedal" || b.Branch != amp.Branch {
				break
			}
			targets = append(targets, j)
		}
		return i, targets
	}
	var pedals []int
	for i, b := range blocks {
		if b.Kind == "nam" && b.Role == "pedal" {
			pedals = append(pedals, i)
		}
	}
	return -1, pedals
}

// PreparePedalEdit appends to the chosen side of the amp or edits an existing
// pedal. Size and credits belong to the capture, not the stage.
func PreparePedalEdit(p config.Preset, index int, e Entry, after bool) (*Ready, error) {
	if p.Rig == nil {
		return nil, errors.New("Rig required")
	}
	p = Clone(p)
	blocks := p.Rig.Blocks
	amp, targets := PedalTargets(blocks)
	if index == -1 && amp < 0 || index != -1 && (index < 0 || index >= len(blocks) || blocks[index].Kind != "nam" || blocks[index].Role != "pedal") {
		return nil, errors.New("Select a pedal stage")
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
			pos := amp
			if after {
				pos = amp + 1
				if len(targets) > 0 {
					pos = max(pos, targets[len(targets)-1]+1)
				}
			}
			p.Rig.Blocks = slices.Insert(blocks, pos, b)
		} else {
			blocks[index] = replaceNAM(blocks[index], e, "pedal")
		}
	}
	return Prepare(p)
}
