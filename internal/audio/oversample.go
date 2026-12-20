package audio

import (
	"context"
	"errors"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

// Rebuild the measured topology, including the second independent model per NAM.
func prepareAtDelay(builder *dsp.RigBuilder, r *dsp.Rig, delay int) (*dsp.Mono, error) {
	if delay == 0 {
		return builder.Prepare(*r)
	}
	m, err := builder.Prepare2x(*r)
	if err == nil && m.OversampleDelay() != delay {
		return nil, errors.New("NAM processing delay changed")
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
	probe.configureRoom(a.RoomPercent)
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

// The probe, the timing run and playback never share state with a live Rig.
func prepareOversample(ctx context.Context, p config.Preset, a config.Audio, check singleBudget) (*library.Ready, admission, error) {
	fallback := func(result admission) (*library.Ready, admission, error) {
		ready, err := library.Prepare(p)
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
	probe, err := builder.Prepare2x(*p.Rig)
	if err != nil {
		return nil, unassessed, err
	}
	if probe.OversampleDelay() == 0 {
		return fallback(unassessed)
	}
	probe.SetGains(p.InputDB, p.OutputDB)
	probe.SetMuted(false)
	if !probe.ProbeRig() {
		return nil, unassessed, errors.New("Non-finite 2x Rig output")
	}
	result, err := check(ctx, probe, a)
	if err != nil {
		return nil, unassessed, err
	}
	if ctx.Err() != nil {
		return nil, unassessed, ctx.Err()
	}
	if result != admitted {
		return fallback(result)
	}
	live, err := prepareAtDelay(builder, p.Rig, probe.OversampleDelay())
	if err != nil {
		return nil, unassessed, err
	}
	live.SetGains(p.InputDB, p.OutputDB)
	return &library.Ready{Preset: p, Mono: live}, admitted, nil
}
