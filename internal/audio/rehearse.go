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
	SceneHint, FromLoad, ToLoad          string
	Factor, Delay, NextFactor, NextDelay int
	Prepare                              time.Duration
	Warmup                               int
	Reason                               string
	Err                                  error
}

type rehearsalRig struct {
	load                  string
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

// Use the rehearsal processor itself, including inherited oversampling,
// alignment and effects. No result is carried into a playback session.
func (r *rehearsalRig) measure(ctx context.Context, m *dsp.Mono, a config.Audio) {
	if r.err != nil {
		return
	}
	r.load = "unassessed"
	if ctx.Err() != nil {
		r.err = ctx.Err()
		return
	}
	if !config.ValidBlockFrames(a.BlockFrames) || a.SampleRateHz != 48000 {
		return
	}
	result, err := checkSingle(ctx, m, a)
	if err != nil {
		r.err = err
		return
	}
	if ctx.Err() != nil {
		r.err = ctx.Err()
		return
	}
	switch result {
	case admitted:
		r.load = "passed"
	case overBudget:
		r.load = "over budget"
	}
}

func applyRehearsalScene(m *dsp.Mono, next rehearsalRig, a config.Audio) error {
	m.SetMuted(true)
	m.ApplyAutoNAM(a.AutoNAMDBu)
	m.SetMuted(false)
	edit := (library.Scene{Edit: next.edit}).EditFor(m.Settings())
	return m.UpdateEffectsAndGains(edit, next.p.InputDB, next.p.OutputDB)
}

// On reload the outgoing processor can be discarded after checking
// whether storing the destination as a scene could avoid a live reload.
func sceneHint(old *dsp.Mono, prev, next rehearsalRig, a config.Audio) string {
	if library.SceneChain(prev.p.Rig) != library.SceneChain(next.p.Rig) {
		return "Different chain or mixer"
	}
	if mix := next.p.Rig.Mixer; mix != nil && mix.ShouldAlign() {
		return "Auto Align may change on reload"
	}
	memory := func(p config.Preset) config.GainMemory {
		if p.GainMemory.Active == "" {
			return config.GainMemory{Active: "A", OtherInput: p.InputDB, OtherOutput: p.OutputDB}
		}
		return p.GainMemory
	}
	if memory(prev.p) != memory(next.p) || (library.Scene{Edit: next.edit}).EditFor(prev.edit) != next.edit {
		return "Gain memory differs"
	}
	err := applyRehearsalScene(old, next, a)
	switch {
	case errors.Is(err, dsp.ErrAutoNAMLive), errors.Is(err, dsp.ErrDriveGainLive):
		return "Scene would require mute"
	case err != nil:
		return "Scene edit unavailable"
	}
	return "Scene candidate · store target controls on current Rig"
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
	if probe {
		first.measure(ctx, active, a)
	}
	prev := first
	var rows []SongTransition
	for i := range songs {
		j := (i + 1) % len(songs)
		if j == 0 && !wrap {
			break
		}
		next, processor := first, (*dsp.Mono)(nil)
		if j != 0 {
			request := mode
			// Validate the edit without negotiating a new factor for an in-place scene.
			if prev.err == nil && songs[j].Preset.Rig != nil &&
				songs[j].SceneInPlace(songs[i].Rig, prev.p.Rig, library.SceneChain(songs[j].Preset.Rig)) {
				request = "1"
			}
			next, processor = prepareSong(ctx, songs[j], a, scale, request)
		}
		row := SongTransition{From: i, To: j, Factor: prev.factor, Delay: prev.delay, NextFactor: next.factor, NextDelay: next.delay, Prepare: next.elapsed, Warmup: next.warmup}
		inPlace := prev.err == nil && next.err == nil && songs[j].SceneInPlace(songs[i].Rig, prev.p.Rig, library.SceneChain(next.p.Rig))
		mismatch := transitionMismatch(prev.delay, prev.factor, next.delay, next.factor)
		switch {
		case prev.err != nil:
			row.Err = prev.err
		case next.err != nil:
			row.Err = next.err
		case inPlace:
			row.Reason = "scene"
			// A scene does not renegotiate oversampling or restart the stream.
			next.factor, next.delay = prev.factor, prev.delay
			row.NextFactor, row.NextDelay = next.factor, next.delay
			row.Prepare, row.Warmup = 0, 0
			processor = active
			// Rehearse transitions between settled songs independently.
			err := applyRehearsalScene(processor, next, a)
			if errors.Is(err, dsp.ErrAutoNAMLive) || errors.Is(err, dsp.ErrDriveGainLive) {
				row.Reason = "mute_scene"
				if errors.Is(err, dsp.ErrDriveGainLive) {
					row.Reason = "mute_drive"
				}
				processor.SetMuted(true)
				edit := (library.Scene{Edit: next.edit}).EditFor(processor.Settings())
				err = processor.UpdateEffectsAndGains(edit, next.p.InputDB, next.p.OutputDB)
			}
			row.Err, next.err = err, err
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
		if probe && processor != nil {
			next.measure(ctx, processor, a)
			if row.Err == nil {
				row.Err = next.err
			}
		}
		if row.Err == nil && !inPlace {
			row.SceneHint = sceneHint(active, prev, next, a)
		}
		row.FromLoad, row.ToLoad = prev.load, next.load
		rows = append(rows, row)
		prev, active = next, processor
	}
	return rows
}
