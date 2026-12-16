package audio

import (
	"context"
	"errors"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

// Rebuild the measured topology, including the second independent model per NAM.
func prepareAtDelay(r *dsp.Rig, delay int) (*dsp.Mono, error) {
	if delay == 0 {
		return r.Prepare()
	}
	m, err := r.Prepare2x()
	if err == nil && m.OversampleDelay() != delay {
		return nil, errors.New("NAM の追加遅延が変わりました")
	}
	return m, err
}

func checkSingle(ctx context.Context, m *dsp.Mono, a config.Audio) (bool, error) {
	// Before opening the device, simulate the fixed stereo capture layout.
	probe, err := newRoute(2, a.InputChannel, a.BlockFrames, m)
	if err != nil {
		return false, nil
	}
	return probe.measureBudget(ctx, nil, probe.halted)
}

type singleBudget func(context.Context, *dsp.Mono, config.Audio) (bool, error)

// The probe, the timing run and playback never share state with a live Rig.
func prepareOversample(ctx context.Context, p config.Preset, a config.Audio, check singleBudget) (*library.Ready, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if p.Rig == nil {
		p.Rig = &dsp.Rig{Blocks: []dsp.Block{{ID: "nam", Kind: "nam", File: p.ModelFile, Mix: 1}}}
	}
	if check == nil || !config.ValidBlockFrames(a.BlockFrames) || a.SampleRateHz != 48000 {
		return library.Prepare(p)
	}
	p, err := library.Pin(p)
	if err != nil {
		return nil, err
	}
	probe, err := p.Rig.Prepare2x()
	if err != nil {
		return nil, err
	}
	if probe.OversampleDelay() == 0 {
		return library.Prepare(p)
	}
	probe.SetGains(p.InputDB, p.OutputDB)
	probe.SetMuted(false)
	if !probe.ProbeRig() {
		return nil, errors.New("2x Rig 非有限出力")
	}
	pass, err := check(ctx, probe, a)
	if err != nil {
		return nil, err
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if !pass {
		return library.Prepare(p)
	}
	live, err := prepareAtDelay(p.Rig, probe.OversampleDelay())
	if err != nil {
		return nil, err
	}
	live.SetGains(p.InputDB, p.OutputDB)
	return &library.Ready{Preset: p, Mono: live}, nil
}
