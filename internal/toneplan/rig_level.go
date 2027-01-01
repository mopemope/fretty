package toneplan

import (
	"context"
	"math"
	"sync"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/riff"
)

// Use the attacks and sustain of the evaluation riff, with short fades
// at the cuts. Limit preparation to 1.2 seconds of inference per Rig.
var levelPhrase = sync.OnceValue(func() []float32 {
	var dry []float32
	for _, s := range riff.Sections() {
		switch s.Name {
		case "hard", "bright", "chord":
			dry = append(dry, evaluationRiff()[s.Start:s.Start+riff.Rate*4/10]...)
			for i := range 240 {
				dry[len(dry)-1-i] *= float32(i) / 240
			}
		}
	}
	return dry
})

// RigLevelTrim measures an independent processor. Use a fixed reference
// tempo so a recall gives the same trim even after a tempo change.
func RigLevelTrim(ctx context.Context, p config.Preset, device *float64, factor int) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	probe, err := new(dsp.RigBuilder).PrepareFactor(*p.Rig, factor)
	if err != nil {
		return 0, err
	}
	probe.SetGains(p.InputDB, 0)
	probe.ApplyAutoNAM(device)
	probe.SetMuted(false)
	out, err := alignedRender(ctx, probe, levelPhrase())
	if err != nil {
		return 0, err
	}
	var meter levelMeter
	meter.add(out[0], out[1])
	lufs, peak := meter.finish()
	// Preserve intentional OUTPUT cuts. Reserve true-peak headroom even
	// when the user starts with a positive OUTPUT or the LUFS gate closes.
	db := 0.
	if lufs != nil {
		db = min(db, -26-*lufs)
	}
	if peak > 0 {
		db = min(db, -3-20*math.Log10(peak)-float64(max(0, p.OutputDB)))
	}
	return db, ctx.Err()
}

// MatchRigLevel runs on the preparation worker, before playback starts.
func MatchRigLevel(ctx context.Context, p config.Preset, m *dsp.Mono, a config.Audio) error {
	if !a.MatchRigLevels || p.Rig == nil {
		return nil
	}
	if _, ok := m.RigTrimDB(); ok {
		return nil
	}
	db, err := RigLevelTrim(ctx, p, a.AutoNAMDBu, m.OversampleFactor())
	if err != nil {
		return err
	}
	m.SetRigTrimDB(db)
	return nil
}
