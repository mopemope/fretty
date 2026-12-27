package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

// Each transfer replaces exactly one state file. Slot imports preserve the
// other selection fields, including history for temporarily absent folders.
type showBackup struct {
	Format  string                 `json:"format"`
	Version int                    `json:"version"`
	Show    *Show                  `json:"show,omitempty"`
	Slots   *[RigSlotCount]rigSlot `json:"slots,omitempty"`
}

const (
	showBackupFormat  = "fretty-show-references"
	showBackupVersion = 2
)

func (b showBackup) validate() error {
	if b.Format != showBackupFormat || (b.Version != 1 && b.Version != showBackupVersion) || (b.Show == nil) == (b.Slots == nil) {
		return errors.New("Invalid Show backup")
	}
	if b.Show != nil {
		return b.Show.validate()
	}
	if *b.Slots == ([RigSlotCount]rigSlot{}) {
		return errors.New("No Rig slots assigned")
	}
	for _, slot := range b.Slots {
		if slot != (rigSlot{}) && !validRef(RigRef(slot)) {
			return errors.New("Invalid Rig slot")
		}
	}
	return nil
}

type transferRig struct {
	local, portable RigRef
	chain           string
	blocks          []dsp.Block
}

// Bind the relative Rig name to the actual stage bytes and saved controls.
// Absolute asset paths can differ across machines. Only the scanned catalog
// supplies filenames, never the incoming document.
func (c *Catalog) transferRig(e Entry, version int) (transferRig, error) {
	p, err := config.LoadRigWithDirs(e.Path, e.dirs)
	if err != nil {
		return transferRig{}, err
	}
	if p.RigHash != e.Hash {
		return transferRig{}, errors.New("Rig changed since scan")
	}
	p, err = Pin(p)
	if err != nil {
		return transferRig{}, err
	}
	chain := SceneChain(p.Rig)
	for i := range p.Rig.Blocks {
		p.Rig.Blocks[i].File = ""
	}
	id := fmt.Sprintf("%q %d %d %+v %s %x", p.Name, p.InputDB, p.OutputDB, p.GainMemory, SceneChain(p.Rig), soundKey(p.Rig))
	// soundKey describes only the audible settings. Version 1 references
	// did not bind the inactive amp gains. Keep those backups readable.
	if version >= 2 {
		for _, b := range p.Rig.Blocks {
			id += fmt.Sprintf(" %d %t", b.AmpGain.OtherDB, b.AmpGain.OtherCompensate)
		}
	}
	portable := RigRef{fileKey(restoredRigName(c.RelativePath(e.Path))), fileKey(id)}
	return transferRig{local: Reference(e.Path, e.Hash), portable: portable, chain: chain, blocks: p.Rig.Blocks}, nil
}

// The read-only Show check resolves copies so it can report every broken reference.
func (c *Catalog) transferResolver(restore bool, version int) func(*RigRef, *SceneBank) error {
	entries := map[string]Entry{}
	names := map[string]int{}
	for _, e := range c.Entries {
		if e.Kind != "rig" {
			continue
		}
		name := fileKey(restoredRigName(c.RelativePath(e.Path)))
		names[name]++
		key := fileKey(e.Path)
		if restore {
			key = name
		}
		if _, dup := entries[key]; dup {
			entries[key] = Entry{}
			continue
		}
		entries[key] = e
	}
	// Opening and hashing can be expensive. Inspect each scanned file once,
	// including failures, then compare every saved revision independently.
	type inspection struct {
		rig transferRig
		err error
	}
	seen := map[string]inspection{}
	return func(ref *RigRef, bank *SceneBank) error {
		e := entries[ref.File]
		if e.Path == "" {
			return errors.New("Rig missing or ambiguous in library")
		}
		result, ok := seen[ref.File]
		if !ok {
			result.rig, result.err = c.transferRig(e, version)
			if result.err == nil && names[result.rig.portable.File] != 1 {
				result.err = fmt.Errorf("Ambiguous relative Rig name for %q", e.Name)
			}
			seen[ref.File] = result
		}
		if result.err != nil {
			return result.err
		}
		r := result.rig
		from, to := r.local, r.portable
		fromChain, toChain := r.chain, r.portable.Hash
		if restore {
			from, to = to, from
			fromChain, toChain = toChain, fromChain
		}
		if *ref != from {
			return fmt.Errorf("Rig %q changed", e.Name)
		}
		if bank != nil {
			if bank.Chain != fromChain || bank.Count != len(r.blocks) {
				return fmt.Errorf("Scene chain changed for %q", e.Name)
			}
			for i, scene := range bank.Slots {
				if scene != nil {
					if err := bank.CheckSlot(i, r.blocks); err != nil {
						return err
					}
				}
			}
			bank.Chain = toChain
		}
		*ref = to
		return nil
	}
}

func (c *Catalog) translate(b showBackup, restore bool) error {
	resolve := c.transferResolver(restore, b.Version)
	if b.Slots != nil {
		for i := range b.Slots {
			if b.Slots[i] != (rigSlot{}) {
				if err := resolve((*RigRef)(&b.Slots[i]), nil); err != nil {
					return fmt.Errorf("Slot %d: %w", i+1, err)
				}
			}
		}
		return nil
	}
	for i := range b.Show.Banks {
		bank := &b.Show.Banks[i]
		if err := resolve(&bank.Rig, bank); err != nil {
			return fmt.Errorf("Bank %d: %w", i+1, err)
		}
	}
	for i := range b.Show.Songs {
		if err := resolve(&b.Show.Songs[i].Rig, nil); err != nil {
			return fmt.Errorf("Song %d: %w", i+1, err)
		}
	}
	for i := range b.Show.Programs {
		if err := resolve(&b.Show.Programs[i].Rig, nil); err != nil {
			return fmt.Errorf("PC %d: %w", b.Show.Programs[i].PC, err)
		}
	}
	return b.Show.validate()
}

func (c *Catalog) BackupShow(out string, slots bool) error {
	b := showBackup{Format: showBackupFormat, Version: showBackupVersion}
	s := Session{Catalog: c}
	if slots {
		if err := s.readSelection(); err != nil {
			return err
		}
		b.Slots = &s.selection.RigSlots
	} else {
		if err := s.loadShow(); err != nil {
			return err
		}
		if s.showBase == (stateRevision{}) {
			return errors.New("No saved Show")
		}
		b.Show = &s.Show
	}
	if err := b.validate(); err != nil {
		return err
	}
	if err := c.translate(b, false); err != nil {
		return err
	}
	data, err := json.Marshal(b)
	if err != nil {
		return err
	}
	if len(data) >= showLimit {
		return errors.New("Show backup too large")
	}
	return publishBackup(out, append(data, '\n'))
}

// Check the document independently of the local catalog. A backup may
// belong to another machine or refer to Rigs that have since moved.
func readShowBackup(file string) (showBackup, []byte, error) {
	var b showBackup
	raw, err := readState(file, showLimit)
	if err != nil {
		return b, nil, err
	}
	if raw == nil {
		return b, nil, os.ErrNotExist
	}
	if err := json.Unmarshal(raw, &b, json.RejectUnknownMembers(true)); err != nil {
		return b, nil, err
	}
	return b, raw, b.validate()
}

func (c *Catalog) RestoreShow(file, apply string, w io.Writer) error {
	b, raw, err := readShowBackup(file)
	if err != nil {
		return err
	}
	if err := c.translate(b, true); err != nil {
		return err
	}
	s := Session{Catalog: c}
	var old selectionFile
	var base stateRevision
	var path string
	var payload any
	limit := int64(showLimit)
	if b.Show != nil {
		if err := s.loadShow(); err != nil {
			return err
		}
		path, err = c.showPath()
		base = s.showBase
		payload = showFile{Version: 1, Show: *b.Show}
	} else {
		limit = selectionLimit
		path, err = c.selectionPath()
		if err != nil {
			return err
		}
		current, err := readState(path, limit)
		if err != nil {
			return err
		}
		fields := map[string]jsontext.Value{}
		if current != nil {
			if json.Unmarshal(current, &old) != nil || json.Unmarshal(current, &fields) != nil || fields == nil || len(old.Favorites) > MaxEntries || len(old.Recent) > MaxEntries {
				return errors.New("Invalid selection state")
			}
			base = sha256.Sum256(current)
		}

		fields["rig_slots"], err = json.Marshal(b.Slots)
		if err != nil {
			return err
		}
		payload = fields
	}
	if err != nil {
		return err
	}
	data, err := json.Marshal(payload, json.Deterministic(true))
	if err != nil {
		return err
	}
	if int64(len(data)) >= limit {
		return errors.New("Restored state too large")
	}
	// Translation replaces portable asset hashes with local Rig revisions.
	// Different backups can therefore produce identical destination rows.
	token := fileKey(fmt.Sprintf("%q %x %x %x", path, base, sha256.Sum256(raw), sha256.Sum256(data)))
	if apply == "" {
		var preview bytes.Buffer
		fmt.Fprintf(&preview, "Destination %q\n", path)
		if b.Version == 1 {
			fmt.Fprintln(&preview, "Version 1 backup cannot verify inactive amp GAIN or trim")
		}
		if b.Show != nil {
			if s.Show.Channel != b.Show.Channel {
				fmt.Fprintf(&preview, "MIDI channel %d -> %d\n", s.Show.Channel+1, b.Show.Channel+1)
			}
			previewRows(&preview, "Song", s.Show.Songs, b.Show.Songs)
			previewRows(&preview, "Scene bank", s.Show.Banks, b.Show.Banks)
			previewRows(&preview, "Binding", s.Show.Bindings, b.Show.Bindings)
			previewRows(&preview, "Program", s.Show.Programs, b.Show.Programs)
		} else {
			previewRows(&preview, "Slot", old.RigSlots[:], b.Slots[:])
		}
		fmt.Fprintf(&preview, "--apply %s\n", token)
		_, err = preview.WriteTo(w)
		return err
	}
	if apply != token {
		return errors.New("Restore preview changed · repeat --check")
	}
	return base.save(path, data, limit)
}

// Both states have already passed validation. Compare serialized records so
// nested practice and scene edits appear even when their names are unchanged.
func previewRows[T any](w *bytes.Buffer, label string, before, after []T) {
	for i := 0; i < max(len(before), len(after)); i++ {
		var old, next []byte
		if i < len(before) {
			old, _ = json.Marshal(before[i])
		}
		if i < len(after) {
			next, _ = json.Marshal(after[i])
		}
		if bytes.Equal(old, next) {
			continue
		}
		if old != nil {
			fmt.Fprintf(w, "- %s %d %s\n", label, i+1, old)
		}
		if next != nil {
			fmt.Fprintf(w, "+ %s %d %s\n", label, i+1, next)
		}
	}
}
