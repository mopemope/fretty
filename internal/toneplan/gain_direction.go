package toneplan

import "slices"

const gainDirectionHint = "Auto NAM cancelled or reversed the proposed IN change. Avoid this adjustment. Keep IN fixed. For v5 compare new plans with different amp_controls.gain_db. For older plans compare amp_knob_db in separate evaluations."

// Compare the gain immediately before the same NAM, not output RMS or
// perceived distortion. The independent knob is common to both renders.
// Use the DSP's applied corrections, including zero for manual IN.
func gainConflict(base, candidate Measurement) bool {
	if base.NAMInputGainDB == nil || candidate.NAMInputGainDB == nil {
		return false
	}
	before, after := base.Settings.Gain, candidate.Settings.Gain
	effective := *candidate.NAMInputGainDB - *base.NAMInputGainDB
	return after > before && effective <= 0 || after < before && effective >= 0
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
