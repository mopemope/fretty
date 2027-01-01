package toneplan

import (
	"context"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

type diRequest struct {
	RenderSettings
	feedback bool       // retain plans and compare exact stereo samples for feedback only
	ID       string     `json:"selection_id"`
	Mode     string     `json:"mode"`
	Plans    []PlanSpec `json:"plans"`
}

func (q diRequest) valid() bool {
	if !q.validRender() || !recording.ValidSelectionID(q.ID) || len(q.Plans) < 1 || len(q.Plans) > 3 || !validComparison(q.Plans) {
		return false
	}
	base := q.Plans[0]
	for _, p := range q.Plans {
		if p.Amp.downloaded() || p.Cab != nil && p.Cab.downloaded() {
			return false
		}
		switch q.Mode {
		case "amp":
			if p.Version != 1 || p.Amp.Role != base.Amp.Role || p.Style != "" || p.Variant != "" || len(p.Steps) != 0 || p.Gain != 0 || p.Bass != 0 || p.Middle != 0 || p.Treble != 0 || p.GateDB != 0 {
				return false
			}
			if (p.Cab == nil) != (base.Cab == nil) || p.Cab != nil && *p.Cab != *base.Cab {
				return false
			}
		case "settings":
			if !p.sameAssets(base) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// Use the complete take. Synthetic section boundaries have no meaning
// here, and every candidate must use the same input window positions.
func measureTake(out stereo, w diWindows) (Measurement, [3]float64) {
	return measureTakeWithMeter(out, w, new(levelMeter))
}

func measureTakeWithMeter(out stereo, w diWindows, meter *levelMeter) (Measurement, [3]float64) {
	var stats stereoStats
	stats.add(out[0], out[1])
	m := stats.result()
	if m.Code != "ok" {
		return m, [3]float64{}
	}
	meter.add(out[0], out[1])
	main := *meter
	m.LUFS, m.TruePeak = main.finish()
	m.Crest = crestDB(max(m.Left.Peak, m.Right.Peak), m.level())
	m.Contrast, m.WindowLost = w.contrast(out[0], out[1])
	var section sectionStats
	var state [2]bandState
	for i, x := range out[0] {
		section.add(x, out[1][i], len(out[0]), &state)
	}
	if section.ac == 0 {
		m.Code = "silent"
	}
	m.checkPeak()
	return m, section.bands
}

func (q diRequest) evaluate(ctx context.Context, dry []float32, w diWindows, r Result) Result {
	cfg, c, err := catalog(ctx, "")
	if err != nil {
		return Failure(err)
	}
	return q.compare(ctx, &Resolver{Catalog: c, autoNAMDBu: cfg.Audio.AutoNAMDBu, levelAudio: &cfg.Audio}, dry, w, r)
}

func (q diRequest) compare(ctx context.Context, resolver *Resolver, dry []float32, w diWindows, r Result) Result {
	if !confirmedRoles(resolver.Catalog, q.Plans) {
		return Failure(Unknown)
	}
	resolved, presets := resolver.resolvePlans(ctx, q.Plans)
	if resolved.Code != "ok" {
		return resolved
	}
	opts, valid := r.beginPlanMeasurement(q.RenderSettings, resolver.autoNAMDBu, q.Plans)
	if !valid {
		return Failure(Invalid)
	}
	presets, resolved = opts.checkShape(ctx, resolved, presets)
	if resolved.Code != "ok" {
		return resolved
	}
	r.Hints = append(r.Hints, resolved.Hints...)
	var outputs []stereo
	if q.feedback {
		r.Plans = resolved.Plans
	}
	preview := opts.matchPreview(ctx, resolver.levelAudio, dry, "selected_di")
	var refBands [3]float64
	for i, p := range presets {
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		m, bands, out := opts.renderTake(ctx, p, dry, w)
		preview.apply(&m)
		if q.feedback {
			m.markDuplicate(out, outputs, r.Measurements)
			outputs = append(outputs, out)
		}
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		m.DelayFrames = q.delayFrames(p.Rig.FX.Delay)
		m.Settings = new(toneSettings(p.Rig.Master, p.Rig.Blocks[0].InDB, p.Rig.Gate, resolved.Plans[i].effects(), resolved.Plans[i].ampControls()))
		if i == 0 {
			refBands = bands
		} else if ref := r.Measurements[0]; ref.Code == "ok" && m.Code == "ok" {
			m.Relative = relativeEnergy(m.level(), ref.level(), bands, refBands, 1)
			if m.Relative != nil && m.LUFS != nil && ref.LUFS != nil {
				m.Relative.Loudness = new(*m.LUFS - *ref.LUFS)
			}
		}
		r.Measurements = append(r.Measurements, m)
	}
	r.Count = len(r.Measurements)
	r.warnMeasurements(0)
	if r.Measurements[0].Code != "ok" {
		r.Code = "no_comparable_audio"
	} else if len(presets) != len(q.Plans) {
		r.narrowedShape(resolved.Plans)
	}
	return r
}

func confirmedRoles(c *library.Catalog, plans []PlanSpec) bool {
	for _, p := range plans {
		for _, e := range c.Entries {
			if e.Kind == "nam" && e.Hash == p.Amp.SHA && id(e) == p.Amp.ID && e.Role != "" && e.Role != p.Amp.Role {
				return false
			}
		}
	}
	return true
}

func (opts renderContext) renderTake(ctx context.Context, p config.Preset, dry []float32, w diWindows) (Measurement, [3]float64, stereo) {
	m := Measurement{Code: "prepare_failed"}
	var bands [3]float64
	if ready, err := opts.prepare(p); err == nil {
		ready.Mono.SetMuted(false)
		out, err := alignedRenderTail(ctx, ready.Mono, dry, opts.tailFrames())
		if err != nil {
			m.Code = "processing_failed"
		} else {
			n := len(dry)
			var meter levelMeter
			m, bands = measureTakeWithMeter(stereo{out[0][:n], out[1][:n]}, w, &meter)
			if opts.tailFrames() > 0 && m.Code != "non_finite" {
				m.finishTail(ctx, ready.Mono, p.Rig.FX.Delay, meter, stereo{out[0][n:], out[1][n:]})
			}
			opts.describe(&m, ready.Mono)
			return m, bands, out
		}
	}
	return m, bands, stereo{}
}
