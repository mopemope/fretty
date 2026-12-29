package audio

import (
	"context"
	"errors"
	"time"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func transitionMismatch(delay, factor, nextDelay, nextFactor int) string {
	if delay != nextDelay {
		return "delay_mismatch"
	}
	// 2x and 4x can have identical delay and different processing costs.
	if factor != nextFactor {
		return "factor_mismatch"
	}
	return ""
}

type SongTransition struct {
	From, To                             int
	Factor, Delay, NextFactor, NextDelay int
	Prepare                              time.Duration
	Warmup                               int
	Reason                               string
	Err                                  error
}

type rehearsalRig struct {
	edit                  dsp.Edit
	p                     config.Preset
	factor, delay, warmup int
	elapsed               time.Duration
	err                   error
}

func prepareSong(ctx context.Context, s library.SongCheck, a config.Audio, scale *float64, mode string) (rehearsalRig, *dsp.Mono) {
	if ctx.Err() != nil {
		return rehearsalRig{err: ctx.Err()}, nil
	}
	if s.Err != nil {
		return rehearsalRig{err: s.Err}, nil
	}
	p := library.Clone(s.Preset)
	p.Rig.FullScale = scale
	start := time.Now()
	var ready *library.Ready
	var err error
	if mode == "" || mode == "1" {
		ready, err = library.PrepareAtTempo(p, s.BPM)
	} else {
		ready, _, err = prepareOversample(ctx, p, a, mode, s.BPM, checkSingle)
	}
	if err != nil {
		return rehearsalRig{err: err}, nil
	}
	m := ready.Mono
	return rehearsalRig{p: ready.Preset, edit: m.Settings(), factor: m.OversampleFactor(), delay: m.OversampleDelay(), warmup: m.SwitchWarmupSamples(), elapsed: time.Since(start)}, m
}

// Rehearse never opens a device. Retain just the previous processor and
// lightweight details of the first song for the optional wrap.
func Rehearse(ctx context.Context, songs []library.SongCheck, a config.Audio, scale *float64, mode string, wrap, probe bool) []SongTransition {
	if !probe {
		mode = "1"
	}
	if len(songs) < 2 {
		return nil
	}
	first, active := prepareSong(ctx, songs[0], a, scale, mode)
	prev := first
	var rows []SongTransition
	for i := range songs {
		j := (i + 1) % len(songs)
		if j == 0 && !wrap {
			break
		}
		next, processor := first, (*dsp.Mono)(nil)
		if j != 0 {
			next, processor = prepareSong(ctx, songs[j], a, scale, mode)
		}
		row := SongTransition{From: i, To: j, Factor: prev.factor, Delay: prev.delay, NextFactor: next.factor, NextDelay: next.delay, Prepare: next.elapsed, Warmup: next.warmup}
		mismatch := transitionMismatch(prev.delay, prev.factor, next.delay, next.factor)
		switch {
		case prev.err != nil:
			row.Err = prev.err
		case next.err != nil:
			row.Err = next.err
		case songs[j].SceneInPlace(songs[i].Rig, prev.p.Rig, library.SceneChain(next.p.Rig)):
			row.Reason = "scene"
			// A scene does not renegotiate oversampling or restart the stream.
			next.factor, next.delay = prev.factor, prev.delay
			row.NextFactor, row.NextDelay = next.factor, next.delay
			row.Prepare, row.Warmup = 0, 0
			processor = active
			// Rehearse transitions between settled songs independently.
			processor.SetMuted(true)
			processor.ApplyAutoNAM(a.AutoNAMDBu)
			processor.SetMuted(false)
			scene := library.Scene{Edit: next.edit}
			edit := scene.EditFor(processor.Settings())
			err := processor.UpdateEffectsAndGains(edit, next.p.InputDB, next.p.OutputDB)
			if errors.Is(err, dsp.ErrAutoNAMLive) || errors.Is(err, dsp.ErrDriveGainLive) {
				row.Reason = "mute_scene"
				if errors.Is(err, dsp.ErrDriveGainLive) {
					row.Reason = "mute_drive"
				}
				processor.SetMuted(true)
				err = processor.UpdateEffectsAndGains(edit, next.p.InputDB, next.p.OutputDB)
			}
			row.Err = err
			processor.SetDelayTempo(songs[j].BPM)
		case mismatch != "":
			row.Reason = mismatch
		case probe:
			r, err := newRoute(max(2, a.InputChannel+1), a.InputChannel, a.BlockFrames, active)
			if err != nil {
				row.Err = err
				break
			}
			r.configureAutoNAM(a.AutoNAMDBu)
			r.configureAmbience(a)
			result, err := r.withinBudget(ctx, prev.p, next.p, songs[j].BPM, new(dsp.RigBuilder))
			row.Err = err
			switch result {
			case admitted:
				row.Reason = "admitted"
			case overBudget:
				row.Reason = "over_budget"
			default:
				row.Reason = "unassessed"
			}
		default:
			row.Reason = "candidate"
		}
		rows = append(rows, row)
		prev, active = next, processor
	}
	return rows
}
