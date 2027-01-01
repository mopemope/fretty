package toneplan

import (
	"context"
	"errors"
	"fmt"
	"math"
	"sync"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/riff"
)

// Use the attacks and sustain of the evaluation riff, with short fades
// at the cuts. The default probe needs 1.2 seconds of inference per Rig.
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

type levelSource struct {
	samples    []float32
	digest     [32]byte
	previewBPM int // Nonzero for an uncached offline comparison.
}

func calibrationSource(path string) (levelSource, error) {
	if path == "" {
		return levelSource{samples: levelPhrase()}, nil
	}
	dry, hash, err := dsp.ReadDIWithDigest(path)
	if err != nil {
		return levelSource{}, err
	}
	if len(dry) < riff.Rate*4/10 {
		return levelSource{}, errors.New("Rig level DI needs at least 400 ms")
	}
	_, rms, _ := centered(dry)
	if !(rms >= .001) || !(monoTruePeak(dry) < 1) {
		return levelSource{}, errors.New("Use an audible, unclipped Rig level DI")
	}
	return levelSource{samples: dry, digest: hash}, nil
}

// RigLevelTrim measures an independent processor. Use a fixed reference
// tempo so a recall gives the same trim even after a tempo change.
func RigLevelTrim(ctx context.Context, p config.Preset, a config.Audio, factor int) (float64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	if p.Rig == nil {
		return 0, errors.New("Rig required")
	}
	source, err := calibrationSource(a.RigLevelDI)
	if err != nil {
		return 0, err
	}
	target, err := source.target(ctx, a, factor, p.Rig.FullScale)
	if err != nil {
		return 0, err
	}
	raw, err := source.measure(ctx, p, a.AutoNAMDBu, factor)
	if err != nil {
		return 0, err
	}
	return levelCorrection(raw.lufs, raw.peak, p.OutputDB, target, p.Rig.FineTrimDB), nil
}

// Measure the reference before OUTPUT, just like each candidate. Never
// recursively match it or count the reference's own fine trim twice.
func (source levelSource) target(ctx context.Context, a config.Audio, factor int, scale *float64) (float64, error) {
	if a.RigLevelReference == "" {
		return -26, nil
	}
	ref, err := config.LoadRigWithDirs(a.RigLevelReference, a.RigLevelDirs)
	if err != nil {
		return 0, fmt.Errorf("Rig level reference: %w", err)
	}
	ref.Rig.FullScale = scale
	raw, err := source.measure(ctx, ref, a.AutoNAMDBu, factor)
	if err != nil {
		return 0, err
	}
	if raw.lufs == nil || *raw.lufs < -50 {
		return 0, errors.New("Rig level reference too quiet")
	}
	return *raw.lufs + levelCorrection(raw.lufs, raw.peak, ref.OutputDB, *raw.lufs, 0), nil
}

type measuredLevel struct {
	lufs *float64
	peak float64
}

func (source levelSource) renderLevel(ctx context.Context, p config.Preset, device *float64, factor int) (measuredLevel, error) {
	probe, err := new(dsp.RigBuilder).PrepareFactor(*p.Rig, factor)
	if err != nil {
		return measuredLevel{}, err
	}
	if source.previewBPM != 0 {
		probe.SetDelayTempo(source.previewBPM)
	}
	probe.SetGains(p.InputDB, 0)
	probe.ApplyAutoNAM(device)
	probe.SetMuted(false)
	out, err := alignedRender(ctx, probe, source.samples)
	if err != nil {
		return measuredLevel{}, err
	}
	var meter levelMeter
	meter.add(out[0], out[1])
	lufs, peak := meter.finish()
	return measuredLevel{lufs, peak}, ctx.Err()
}

// Keep manual OUTPUT cuts independent. Never amplify gated-out or very
// faint signals, even if a positive fine adjustment was requested.
func levelCorrection(lufs *float64, peak float64, output int, target, fine float64) float64 {
	db := 0.
	if lufs != nil && *lufs >= -50 {
		db = min(dsp.MaxRigBoostDB, target-*lufs+fine)
	} else {
		db = min(0, fine)
	}
	if peak > 0 {
		db = min(db, -3-20*math.Log10(peak)-float64(max(0, output)))
	}
	return db
}

// MatchRigLevel runs on the preparation worker, before playback starts.
func MatchRigLevel(ctx context.Context, p config.Preset, m *dsp.Mono, a config.Audio) error {
	if !a.MatchRigLevels || p.Rig == nil {
		return nil
	}
	if _, ok := m.RigTrimDB(); ok {
		return nil
	}
	db, err := RigLevelTrim(ctx, p, a, m.OversampleFactor())
	if err != nil {
		return err
	}
	m.SetRigTrimDB(db)
	return nil
}

// RigMatch projects a constant gain on the existing offline measurement.
// It never changes the samples, comparison ranking or clip classification.
type RigMatch struct {
	Source     string   `json:"source"`
	Enabled    bool     `json:"enabled"`
	Target     *float64 `json:"target_lufs,omitempty"`
	Before     *float64 `json:"before_lufs,omitempty"`
	After      *float64 `json:"after_lufs,omitempty"`
	Trim       float64  `json:"trim_db"`
	BeforePeak float64  `json:"before_true_peak"`
	AfterPeak  float64  `json:"after_true_peak"`
}

// Use only the evaluation phrase or the explicitly selected DI. Never
// open the player's live calibration DI from an MCP request.
func (opts renderContext) matchPreview(ctx context.Context, a *config.Audio, dry []float32, name string) *RigMatch {
	if a == nil {
		return nil
	}
	preview := &RigMatch{Source: name, Enabled: a.MatchRigLevels}
	if a.MatchRigLevels {
		audio := *a
		if !opts.AutoNAM {
			audio.AutoNAMDBu = nil
		}
		source := levelSource{samples: dry, previewBPM: opts.BPM}
		target, err := source.target(ctx, audio, opts.NAMFactor, nil)
		if err != nil {
			return nil
		}
		preview.Target = &target
	}
	return preview
}

func (preview *RigMatch) apply(m *Measurement) {
	if preview == nil || (m.Code != "ok" && m.Code != "clipped" && m.Code != "silent") {
		return
	}
	row := *preview
	row.Before, row.BeforePeak = m.LUFS, m.safetyPeak()
	if row.Enabled {
		row.Trim = levelCorrection(row.Before, row.BeforePeak, 0, *row.Target, 0)
	}
	if row.Before != nil {
		row.After = new(*row.Before + row.Trim)
	}
	row.AfterPeak = row.BeforePeak * math.Pow(10, row.Trim/20)
	m.RigMatch = &row
}
