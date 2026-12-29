package audio

import (
	"context"
	"errors"
	"slices"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

// Rebuild the measured topology, including all independent phases per NAM.
func prepareAtDelay(builder *dsp.RigBuilder, r *dsp.Rig, delay, factor int) (*dsp.Mono, error) {
	m, err := builder.PrepareFactor(*r, factor)
	if err == nil && m.OversampleDelay() != delay {
		return nil, errors.New("Rig processing delay changed")
	}
	return m, err
}

type admission int

const (
	unassessed admission = iota
	overBudget
	admitted
)

func checkSingle(ctx context.Context, m *dsp.Mono, a config.Audio) (admission, error) {
	// Before opening the device, simulate a stereo capture layout, widened to
	// carry the selected input channel of a multichannel interface.
	probe, err := newRoute(max(2, a.InputChannel+1), a.InputChannel, a.BlockFrames, m)
	if err != nil {
		return unassessed, nil
	}
	probe.configureAutoNAM(a.AutoNAMDBu)
	probe.configureAmbience(a)
	pass, err := probe.measureBudget(ctx, nil, probe.halted)
	if err != nil || ctx.Err() != nil || probe.halted() || m.Muted() {
		return unassessed, err
	}
	if !pass {
		return overBudget, nil
	}
	return admitted, nil
}

type singleBudget func(context.Context, *dsp.Mono, config.Audio) (admission, error)

func hasNAM(p config.Preset) bool {
	if p.Rig == nil {
		return p.ModelFile != ""
	}
	return slices.ContainsFunc(p.Rig.Blocks, func(b dsp.Block) bool { return b.Kind == "nam" })
}

// The probe, the timing run and playback never share state with a live Rig.
func prepareOversample(ctx context.Context, p config.Preset, a config.Audio, mode string, bpm int, check singleBudget) (*library.Ready, admission, error) {
	fallback := func(result admission) (*library.Ready, admission, error) {
		ready, err := library.PrepareAtTempo(p, bpm)
		if err == nil && hasNAM(p) {
			ready.Mono.SetQualityRequest(mode)
		}
		return ready, result, err
	}
	if ctx.Err() != nil {
		return nil, unassessed, ctx.Err()
	}
	if p.Rig == nil {
		p.Rig = &dsp.Rig{Blocks: []dsp.Block{{ID: "nam", Kind: "nam", File: p.ModelFile, Mix: 1}}}
	}
	if check == nil || !config.ValidBlockFrames(a.BlockFrames) || a.SampleRateHz != 48000 {
		return fallback(unassessed)
	}
	p, err := library.Pin(p)
	if err != nil {
		return nil, unassessed, err
	}
	builder := new(dsp.RigBuilder)
	factor := 2
	if mode == "4" || mode == "auto" {
		factor = 4
	}
	for {
		probe, err := builder.PrepareFactor(*p.Rig, factor)
		if err != nil {
			return nil, unassessed, err
		}
		if probe.OversampleFactor() == 1 {
			return fallback(unassessed)
		}
		probe.SetDelayTempo(bpm)
		probe.SetGains(p.InputDB, p.OutputDB)
		probe.SetMuted(false)
		if !probe.ProbeRig() {
			return nil, unassessed, errors.New("Non-finite oversampled Rig output")
		}
		result, err := check(ctx, probe, a)
		if err != nil {
			return nil, unassessed, err
		}
		if ctx.Err() != nil {
			return nil, unassessed, ctx.Err()
		}
		if result == overBudget && mode == "auto" && factor == 4 {
			factor = 2
			continue
		}
		if result != admitted {
			return fallback(result)
		}
		live, err := prepareAtDelay(builder, p.Rig, probe.OversampleDelay(), factor)
		if err != nil {
			return nil, unassessed, err
		}
		live.SetQualityRequest(mode)
		live.SetDelayTempo(bpm)
		live.SetGains(p.InputDB, p.OutputDB)
		return &library.Ready{Preset: p, Mono: live}, admitted, nil
	}
}
