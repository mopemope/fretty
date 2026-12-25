package library

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/mopemope/fretty/internal/config"
)

// SongCheck records the first reference error for one song, or nil on success.
type SongCheck struct {
	Name string
	Err  error
}

// CheckSavedSetlist reads only the Show, without opening a playback session.
func (c *Catalog) CheckSavedSetlist() ([]SongCheck, error) {
	show, _, err := c.readShow()
	if err != nil {
		return nil, err
	}
	if err := show.validateFields(); err != nil {
		return nil, err
	}
	s := Session{Catalog: c, Show: show}
	return s.checkSongs(context.Background()), nil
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
	chain string
	count int
	err   error
}

func (s *Session) checkSongs(ctx context.Context) []SongCheck {
	results := make([]SongCheck, len(s.Show.Songs))
	checked := make(map[RigRef]checkedRig)
	for i, song := range s.Show.Songs {
		if ctx.Err() != nil {
			return nil
		}
		results[i].Name = song.Name
		rig, ok := checked[song.Rig]
		if !ok {
			rig = s.checkSongRig(ctx, song.Rig)
			checked[song.Rig] = rig
		}
		if rig.err != nil || song.Scene == 0 {
			results[i].Err = rig.err
			continue
		}
		bank, _ := s.Show.Bank(song.Rig)
		switch {
		case bank.Slots[song.Scene-1] == nil:
			results[i].Err = fmt.Errorf("Scene %c missing", 'A'+song.Scene-1)
		case bank.Count != rig.count || bank.Chain != rig.chain:
			results[i].Err = fmt.Errorf("Scene %c chain changed", 'A'+song.Scene-1)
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
	return checkedRig{chain: SceneChain(p.Rig), count: len(p.Rig.Blocks)}
}
