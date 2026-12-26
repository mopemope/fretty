package library

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/mopemope/fretty/internal/config"
)

// SongCheck carries a pinned snapshot with the selected scene applied when
// the references pass. Preparing a processor is a separate offline step.
type SongCheck struct {
	Song
	Preset config.Preset
	Err    error
}

type ReferenceCheck struct {
	Label string
	Err   error
}

type ShowCheck struct {
	Songs              []SongCheck
	ShowRefs, SlotRefs []ReferenceCheck
	ShowErr, SlotsErr  error
}

// CheckSavedSetlist reads only the Show, without opening a playback session.
func (c *Catalog) CheckSavedSetlist() ([]SongCheck, error) {
	report := c.CheckSavedShow(false)
	return report.Songs, report.ShowErr
}

// CheckSavedShow keeps the two independently backed up files separate. An
// unreadable Show must not hide broken slots, or vice versa.
func (c *Catalog) CheckSavedShow(all bool) ShowCheck {
	show, base, err := c.readShow()
	if err == nil && all && base == (stateRevision{}) {
		err = errors.New("No saved Show")
	}
	if err == nil {
		err = show.validateFields()
	}
	report := ShowCheck{ShowErr: err}
	if err == nil {
		s := Session{Catalog: c, Show: show}
		report.Songs = s.checkSongs(context.Background())
	}
	if !all {
		return report
	}

	// Run the backup resolver on copies. A locally playable song can still
	// have an ambiguous relative name on transfer.
	resolve := c.transferResolver(false)
	if report.ShowErr == nil {
		for i, bank := range show.Banks {
			report.ShowRefs = append(report.ShowRefs, ReferenceCheck{fmt.Sprintf("Bank %d", i+1), resolve(&bank.Rig, &bank)})
		}
		for i, song := range show.Songs {
			if report.Songs[i].Err != nil {
				continue
			}
			if err := resolve(&song.Rig, nil); err != nil {
				report.ShowRefs = append(report.ShowRefs, ReferenceCheck{fmt.Sprintf("Song %d", i+1), err})
			}
		}
		for _, p := range show.Programs {
			report.ShowRefs = append(report.ShowRefs, ReferenceCheck{fmt.Sprintf("PC %d", p.PC), resolve(&p.Rig, nil)})
		}
	}
	state, _, err := c.readSelectionFile()
	report.SlotsErr = err
	for i, slot := range state.RigSlots {
		if slot == (rigSlot{}) {
			continue
		}
		ref := RigRef(slot)
		var err error
		if !validRef(ref) {
			err = errors.New("Invalid Rig slot")
		} else {
			err = resolve(&ref, nil)
		}
		report.SlotRefs = append(report.SlotRefs, ReferenceCheck{fmt.Sprintf("Slot %d", i+1), err})
	}
	return report
}

// SetlistCheck snapshots the UI-owned catalog and Show before starting a worker.
// Results follow setlist order. Cancellation discards the partial report.
// Only inspect references. Playback still owns model preparation and admission.
func (s *Session) SetlistCheck() func(context.Context) []SongCheck {
	snapshot := Session{
		Catalog: &Catalog{Entries: slices.Clone(s.Entries), Exclusions: slices.Clone(s.Exclusions)},
		Show:    Show{Songs: slices.Clone(s.Show.Songs), Banks: slices.Clone(s.Show.Banks)},
	}
	return snapshot.checkSongs
}

type checkedRig struct {
	chain  string
	preset config.Preset
	err    error
}

func (s *Session) checkSongs(ctx context.Context) []SongCheck {
	results := make([]SongCheck, len(s.Show.Songs))
	checked := make(map[RigRef]checkedRig)
	for i, song := range s.Show.Songs {
		if ctx.Err() != nil {
			return nil
		}
		result := &results[i]
		result.Song = song
		rig, ok := checked[song.Rig]
		if !ok {
			rig = s.checkSongRig(ctx, song.Rig)
			checked[song.Rig] = rig
		}
		if rig.err != nil {
			result.Err = rig.err
			continue
		}
		result.Preset = Clone(rig.preset)
		if song.Scene == 0 {
			continue
		}
		bank, _ := s.Show.Bank(song.Rig)
		scene := bank.Slots[song.Scene-1]
		switch {
		case scene == nil:
			result.Err = fmt.Errorf("Scene %c missing", 'A'+song.Scene-1)
		case bank.Count != len(rig.preset.Rig.Blocks) || bank.Chain != rig.chain:
			result.Err = fmt.Errorf("Scene %c chain changed", 'A'+song.Scene-1)
		default:
			ApplyRigSettings(result.Preset.Rig, scene.Edit)
			result.Preset.InputDB, result.Preset.OutputDB = scene.Input, scene.Output
		}
	}
	return results
}

func (s *Session) checkSongRig(ctx context.Context, ref RigRef) checkedRig {
	e, status := s.ResolveRig(ref)
	if status != RigSlotReady {
		return checkedRig{err: fmt.Errorf("Rig %s", status)}
	}
	p, err := config.LoadRigWithDirs(e.Path, e.dirs)
	if err != nil {
		return checkedRig{err: fmt.Errorf("Rig load failed: %w", err)}
	}
	if p.RigHash != ref.Hash {
		return checkedRig{err: errors.New("Rig changed since scan")}
	}
	for i := range p.Rig.Blocks {
		if err := ctx.Err(); err != nil {
			return checkedRig{err: err}
		}
		_, hash, err := p.Rig.ReadBlockAsset(i)
		if err != nil {
			return checkedRig{err: err}
		}
		p.Rig.Blocks[i].SHA256 = hash
	}
	return checkedRig{chain: SceneChain(p.Rig), preset: p}
}
