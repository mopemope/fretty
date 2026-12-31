package toneplan

import (
	"context"
	"slices"

	"github.com/mopemope/fretty/internal/config"
)

const gainDirectionHint = "Auto NAM cancelled or reversed the proposed IN change. Keep IN fixed. For a shared edit, first use tone_evaluate with the same edit_id and take plan_result.plans[0] as base. If GAIN is unlocked, use tone_refine with gain_db for saved amp_controls.gain_db. Omit amp_knob_db and amp_level_trim with v5."

// Compare the gain immediately before the same NAM, not output RMS or
// perceived distortion. Count both stage IN and independent GAIN.
// Use the DSP's applied corrections, including zero for manual IN.
func gainConflict(base, candidate Measurement) bool {
	if base.NAMInputGainDB == nil || candidate.NAMInputGainDB == nil {
		return false
	}
	before := base.Settings.Gain + base.Settings.Controls.GainDB
	after := candidate.Settings.Gain + candidate.Settings.Controls.GainDB
	effective := *candidate.NAMInputGainDB - *base.NAMInputGainDB
	return wrongDirection(after-before, effective)
}

func wrongDirection(requested int, effective float64) bool {
	// Fractional dBu references can leave a rounding residue after a
	// whole-dB edit cancels the trim. This is far below float32 gain precision.
	const epsilonDB = 1e-10
	return requested > 0 && effective <= epsilonDB || requested < 0 && effective >= -epsilonDB
}

// Only the newest coordinated step expresses a direction. Earlier shape
// history must not restrict a subsequent numeric comparison. All plans in
// this validated group use the same NAM and independent GAIN, so only the
// zero-IN preset needs preparing to obtain the actual trim.
func (opts renderContext) checkShape(ctx context.Context, plans Result, presets []config.Preset) ([]config.Preset, Result) {
	if !opts.AutoNAM || opts.device == nil || len(plans.Plans) < 2 || plans.Plans[1].ShapeLabel() == "" || !switchesAutoTrim(plans.Plans) {
		return presets, plans
	}
	var trim float64
	for _, p := range presets {
		if p.Rig.Blocks[0].InDB != 0 {
			continue
		}
		// Probe failures belong to individual measurements. Only the
		// input calibration is needed here, independent of oversampling.
		mono, err := p.Rig.Prepare()
		if ctx.Err() != nil {
			return nil, Failure(cancelled)
		}
		if err != nil {
			return nil, Failure(Unsupported)
		}
		trim = mono.ApplyAutoNAM(opts.device)
		break
	}
	input := func(p config.Preset) (int, float64) {
		amp := p.Rig.Blocks[0]
		set := amp.InDB + amp.AmpGain.DB
		if amp.InDB == 0 {
			return set, float64(set) + trim
		}
		return set, float64(set)
	}
	before, actual := input(presets[0])
	for i := len(presets) - 1; i > 0; i-- {
		after, next := input(presets[i])
		if wrongDirection(after-before, next-actual) {
			presets = slices.Delete(presets, i, i+1)
			plans.Plans = slices.Delete(plans.Plans, i, i+1)
		}
	}
	plans.Count = len(presets)
	if plans.Count == 1 {
		return nil, Result{Version: 1, Code: "gain_direction_conflict", Hints: []string{gainDirectionHint}}
	}
	if !switchesAutoTrim(plans.Plans) {
		plans.Hints = nil
	}
	return presets, plans
}

func (r *Result) narrowedShape(plans []PlanSpec) {
	if slices.ContainsFunc(r.Measurements, func(m Measurement) bool { return m.Code != "ok" }) {
		r.Code = "comparison_unavailable"
		r.Hints = append(r.Hints, "Check the remaining measurements before staging. Auto NAM omitted an IN change.")
		return
	}
	r.PlanResult = &Result{Version: 1, Code: "ok", Count: len(plans), Plans: plans}
	r.Hints = append(r.Hints, "Auto NAM cancelled or reversed an IN change. Use only the filtered plan_result for approved staging.")
}

func (r *Result) noteGainConflict() {
	if !switchesAutoTrim(r.Plans) {
		r.Hints = slices.DeleteFunc(r.Hints, func(h string) bool { return h == AutoTrimHint })
	}
	if r.Count > 1 {
		r.Hints = append(r.Hints, "Omitted variations where Auto NAM cancelled or reversed the proposed IN change.")
		return
	}
	r.Hints = append(r.Hints, gainDirectionHint)
	if r.Code == "ok" {
		r.Code = "gain_direction_conflict"
	}
}

// A measured guide starts with two variants and a flat reference. If
// only one variant survives, put flat first as for any two-plan replay.
// Keep the samples aligned for duplicate checks and recompute comparisons.
func (r *Result) filterGuide(outputs []stereo) []stereo {
	ref := referenceIndex(r.Plans)
	order := []int{ref}
	for i, m := range r.Measurements {
		if i != ref && !gainConflict(r.Measurements[ref], m) {
			order = append(order, i)
		}
	}
	if len(order) == r.Count {
		return outputs
	}
	plans, rows := r.Plans, r.Measurements
	r.Plans, r.Measurements = nil, nil
	var kept []stereo
	for _, i := range order {
		r.Plans = append(r.Plans, plans[i])
		r.Measurements = append(r.Measurements, rows[i])
		kept = append(kept, outputs[i])
	}
	r.Count = len(order)
	r.noteGainConflict()
	return kept
}
