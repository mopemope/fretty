package library

import (
	"errors"
	"slices"

	"github.com/mopemope/fretty/internal/config"
)

// PrepareCabEdit edits a private snapshot. Keep other stages, branch routing
// and the target's settings, but use the new IR's own provenance.
func PrepareCabEdit(p config.Preset, index int, e Entry) (*Ready, error) {
	if p.Rig == nil || index < -1 || index >= len(p.Rig.Blocks) || index >= 0 && !p.Rig.Blocks[index].IsCabIR() {
		return nil, errors.New("Select a Cab IR")
	}
	if e.Path == "" && index < 0 || e.Path != "" && e.Kind != "ir" {
		return nil, errors.New("Select a Cab IR file")
	}
	p = Clone(p)
	blocks := p.Rig.Blocks
	if index >= 0 {
		old := blocks[index]
		if e.Path == "" {
			p.Rig.Blocks = slices.Delete(blocks, index, index+1)
		} else if !e.samePinnedAsset(old) {
			b := e.Block(old.ID)
			b.Role, b.Branch = "cab", old.Branch
			b.Mix, b.Bypass, b.EQ, b.InDB, b.OutDB = old.Mix, old.Bypass, old.EQ, old.InDB, old.OutDB
			blocks[index] = b
		}
	} else {
		if len(blocks) >= 8 {
			return nil, errors.New("Maximum of 8 stages")
		}
		b := e.Block(newID(blocks))
		b.Role = "cab"
		pos := len(blocks)
		for pos > 0 && (blocks[pos-1].Role == "room" || blocks[pos-1].Role == "reverb") && (blocks[pos-1].Branch == "" || blocks[pos-1].Branch == "post") {
			pos--
		}
		if pos > 0 && blocks[pos-1].Branch != "" {
			b.Branch = "post"
		}
		p.Rig.Blocks = slices.Insert(blocks, pos, b)
	}
	return Prepare(p)
}
