package toneplan

import "context"

// Use the same direction for the proposed control and measured check.
func targetBand(trait string, amount, fallback int) int {
	switch trait {
	case "tight", "scooped", "smooth":
		return -amount
	case "full", "forward", "bright":
		return amount
	case "balanced":
		return 0
	}
	return fallback
}

// A target uses custom controls, never a named preset with edited values.
// The flat control comes first, as in feedback, DI and manual comparisons.
func (t Target) variations(base PlanSpec) []PlanSpec {
	plans := []PlanSpec{base}
	for i, voice := range styles[t.Style] {
		p := base
		p.Version, p.Gain, p.GateDB = 3, voice.gain, voice.gate
		switch t.Gain {
		case "clean":
			p.Gain = -2 * (i + 1)
		case "crunch":
			p.Gain = i + 1
		case "high":
			p.Gain = i + 2
		}
		p.Bass = targetBand(t.Bass, i+1, voice.bass)
		p.Middle = targetBand(t.Middle, i+1, voice.middle)
		p.Treble = targetBand(t.Treble, i+2, voice.treble)
		plans = append(plans, p)
	}
	return plans
}

// Direction only, relative to this capture at flat settings. Neither the
// input trim nor a band ratio establishes the amount of perceived drive.
type TargetCheck struct {
	Bass   string `json:"bass,omitempty"`
	Middle string `json:"middle,omitempty"`
	Treble string `json:"treble,omitempty"`
}

func (t Target) check(d *ToneDelta) *TargetCheck {
	if d == nil {
		d = &ToneDelta{}
	}
	direction := func(trait string, delta *float64) string {
		want := targetBand(trait, 1, 0)
		if want == 0 {
			return ""
		}
		if delta == nil {
			return "unavailable"
		}
		if *delta == 0 {
			return "unchanged"
		}
		if (*delta < 0) == (want < 0) {
			return "aligned"
		}
		return "opposite"
	}
	check := TargetCheck{direction(t.Bass, d.Low), direction(t.Middle, d.Mid), direction(t.Treble, d.High)}
	if check == (TargetCheck{}) {
		return nil
	}
	return &check
}

func (t Target) guide(ctx context.Context, a *Resolver, base PlanSpec, prepare bool, request RenderSettings) Result {
	r := a.evaluateGroup(ctx, t.variations(base), request, true)
	if prepare && len(r.Measurements) == 0 {
		return r
	}
	for i := 1; i < len(r.Measurements); i++ {
		r.Measurements[i].TargetCheck = t.check(r.Measurements[i].Relative)
	}
	r.Hints = append(r.Hints, "Flat first. Check target_check against RMS-matched bands. Gain is a starting point. Picking, dynamics and sustain inform selection and FX separately.")
	if prepare {
		return r
	}
	return measuredGuide(r)
}

func measuredGuide(r Result) Result {
	if len(r.Measurements) == 0 {
		return guidePlanError(r.Code)
	}
	if r.Code == "gain_direction_conflict" {
		r.Plans = nil
		r.GuideResult = guidance(r.Code, "review_gain", gainDirectionHint).GuideResult
		return r
	}
	if r.Code != "ok" {
		r.Plans = nil
		r.GuideResult = guidance(r.Code, "check_assets", "No usable measurements. Check the selected assets and levels.").GuideResult
		return r
	}
	r.PlanResult = &Result{Version: r.Version, Code: r.Code, Count: r.Count, Plans: r.Plans}
	r.Plans = nil
	r.GuideResult = guidance("ready", "compare", "Review these measurements. Use only plan_result for approved staging.").GuideResult
	return r
}
