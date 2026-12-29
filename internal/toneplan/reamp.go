package toneplan

import (
	"context"
	"errors"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

// Reamp values are immutable snapshots. A worker replacing B shares the
// original DI and rendered A. The callback only receives playback buffers.
type Reamp struct {
	Pair            recording.Pair
	BPM             int
	dry             []float32
	diHash, mixHash [32]byte
	Rigs            [2]*Loop
	ref             *Reference
	windows         diWindows
}

type Loop struct {
	Name   string
	preset config.Preset
	Audio  [2][]float32
	Row    Comparison
}

var ErrReampChanged = errors.New("Selection changed. Rescan and select again")

func SelectTake(pair recording.Pair, bpm int) (Reamp, error) {
	if pair.DI.Frames == 0 {
		return Reamp{}, errors.New("Choose a take with DI")
	}
	if bpm < dsp.MinBPM || bpm > dsp.MaxBPM {
		return Reamp{}, errors.New("Invalid tempo")
	}
	dry, hash, err := pair.ReadDI()
	if err != nil {
		return Reamp{}, ErrReampChanged
	}
	_, windows := analyzeDI(dry)
	return Reamp{Pair: pair, dry: dry, diHash: hash, BPM: bpm, windows: windows}, nil
}

func (s Reamp) Check(ctx context.Context, cfg config.Config) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !s.Pair.Unchanged(true, s.diHash) || s.ref != nil && !s.Pair.Unchanged(false, s.mixHash) {
		return ErrReampChanged
	}
	for _, loop := range s.Rigs {
		if loop == nil {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		p, err := cfg.LoadRig(loop.preset.RigPath)
		if err != nil || p.RigHash != loop.preset.RigHash {
			return ErrReampChanged
		}
		if _, err := library.Pin(loop.preset); err != nil {
			return ErrReampChanged
		}
	}
	return ctx.Err()
}

func (s Reamp) WithRig(ctx context.Context, cfg config.Config, entry library.Entry) (Reamp, error) {
	if entry.Kind != "rig" || len(s.dry) == 0 {
		return s, errors.New("Select DI and a saved Rig")
	}
	i := 0
	if a := s.Rigs[0]; a != nil {
		if entry.Path == a.Name {
			return s, errors.New("Choose a different Rig for B")
		}
		if b := s.Rigs[1]; b != nil && b.Name == entry.Path {
			return s, s.Check(ctx, cfg)
		}
		i = 1
	}
	if err := ctx.Err(); err != nil {
		return s, err
	}
	p, err := cfg.LoadRig(entry.Path)
	if err != nil || p.RigHash != entry.Hash {
		return s, ErrReampChanged
	}
	p, err = library.Pin(p)
	if err != nil {
		return s, ErrReampChanged
	}
	audio, row, err := renderPinnedLoop(ctx, p, s.dry, cfg.Audio.AutoNAMDBu, s.BPM, &s.windows)
	if err != nil {
		return s, err
	}
	s.Rigs[i] = &Loop{Name: entry.Path, preset: p, Audio: audio, Row: row}
	return s, s.Check(ctx, cfg)
}

func (s Reamp) WithMix(ctx context.Context, cfg config.Config) (Reamp, error) {
	if s.ref != nil {
		s.ref = nil
		return s, s.Check(ctx, cfg)
	}
	if !s.Pair.Aligned() {
		return s, errors.New("Reference needs Mix + DI with equal lengths")
	}
	out, hash, err := s.Pair.ReadMix()
	if err != nil {
		return s, ErrReampChanged
	}
	ref, err := newReference(out, 2, s.dry)
	if err != nil {
		return s, err
	}
	s.ref, s.mixHash = ref, hash
	return s, s.Check(ctx, cfg)
}

func (s Reamp) Mix() *Measurement {
	if s.ref == nil {
		return nil
	}
	return &s.ref.target.m
}

// Delta uses the same phrase and RMS-normalized band energies as WAV
// matching. Only report a match distance for usable, unclipped signals.
func (s Reamp) Delta(i int) (*ToneDelta, *MatchDelta) {
	row := s.Rigs[i].Row
	if s.ref != nil {
		base := s.ref.target
		if d, ok := (matchSignal{m: row.Measurement, bands: row.bands}).delta(base); ok {
			return relativeEnergy(row.level(), base.m.level(), row.bands, base.bands, 1), &d
		}
		return nil, nil
	}
	if i == 0 {
		return nil, nil
	}
	a := s.Rigs[0].Row
	return relativeEnergy(row.level(), a.level(), row.bands, a.bands, 1), nil
}

// EditSource shares the selected immutable DI with a new Amp session.
// The editor may change the cloned preset but never the picker snapshot.
func (s Reamp) EditSource() (config.Preset, []float32, error) {
	if s.Rigs[0] == nil || s.Rigs[1] != nil || len(s.dry) == 0 || s.Rigs[0].preset.Rig == nil {
		return config.Preset{}, nil, errors.New("Choose only Rig A to edit")
	}
	return library.Clone(s.Rigs[0].preset), s.dry, nil
}

// RenderEdits uses the picker's pre-trim measurements for in-memory snapshots.
// These are temporary renders, never a recording selection or a save.
func RenderEdits(ctx context.Context, rigs [2]config.Preset, dry []float32, device *float64, bpm int) ([2]Loop, error) {
	var loops [2]Loop
	for i, rig := range rigs {
		if err := ctx.Err(); err != nil {
			return [2]Loop{}, err
		}
		p, err := library.Pin(rig)
		if err != nil {
			return [2]Loop{}, err
		}
		// No performance-contrast windows needed for the A/B tone balance.
		audio, row, err := renderPinnedLoop(ctx, p, dry, device, bpm, &diWindows{})
		if err != nil {
			return [2]Loop{}, err
		}
		loops[i] = Loop{Audio: audio, Row: row}
	}
	a, b := loops[0].Row, loops[1].Row
	loops[1].Row.Relative = relativeEnergy(b.level(), a.level(), b.bands, a.bands, 1)
	return loops, ctx.Err()
}
