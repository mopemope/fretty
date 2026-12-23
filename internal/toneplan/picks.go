package toneplan

import (
	"context"
	"slices"

	"github.com/mopemope/fretty.go/internal/riff"
)

type compareRequest struct {
	Picks []pick  `json:"picks"`
	Focus *string `json:"focus"`
}

func FocusSections() []string {
	var names []string
	for _, s := range riff.Sections() {
		names = append(names, s.Name)
	}
	return names
}

func (q compareRequest) valid() bool {
	if len(q.Picks) < 2 || len(q.Picks) > 3 || q.Focus != nil && !slices.Contains(FocusSections(), *q.Focus) {
		return false
	}
	for _, p := range q.Picks {
		if !p.valid() {
			return false
		}
	}
	return true
}

// Independent picks need not share an edit history. Validate each original
// before taking a v3 snapshot of its effective controls. This keeps the
// single-edit comparison checks in evaluate and stage intact.
func (q compareRequest) compare(ctx context.Context, resolver *Resolver) Result {
	var queue proposalSnapshot
	var plans []PlanSpec
	seen := make(map[ToneSettings]bool)
	for _, source := range q.Picks {
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		p, err := queue.selectPlan(source)
		if err != nil {
			return Failure(err)
		}
		if _, err := p.annotated(); err != nil {
			return Failure(err)
		}
		if len(plans) > 0 && !plans[0].sameAssets(p) {
			return Result{Version: 1, Code: "different_assets", Hints: []string{"Pick the same NAM, cabinet and roles. Check asset_group within one tone_history response."}}
		}
		v, err := p.controls()
		if err != nil {
			return Failure(err)
		}
		if seen[v] {
			return Result{Version: 1, Code: "duplicate_settings", Hints: []string{"Choose distinct final controls. Two picks resolve to the same sound settings."}}
		}
		seen[v] = true
		plans = append(plans, PlanSpec{
			Version: 3, Amp: p.Amp, Cab: p.Cab, Gain: v.Gain, GateDB: v.Gate,
			Bass: v.Bass, Middle: v.Middle, Treble: v.Treble,
		})
	}
	r := resolver.evaluate(ctx, plans)
	if len(r.Measurements) == 0 {
		return r
	}
	// Preserve pick order and never substitute a different reference if an
	// asset failed or the selected controls produced silence.
	r.compactComparison(q.Focus)
	return r
}

func (r *Result) compactComparison(focus *string) {
	plan := &Result{Version: r.Version, Code: r.Code, Count: r.Count, Plans: r.Plans}
	r.Plans = nil
	rows := make([]Comparison, len(r.Measurements))
	matchable := true
	for i := range r.Measurements {
		m := &r.Measurements[i]
		if m.Code != "ok" {
			r.Code = "comparison_unavailable"
		}
		matchable = matchable && m.Code == "ok" && m.LUFS != nil
		// The comparison offers one attenuation suggestion, based on LUFS.
		m.Trim = nil
		rows[i].Measurement = *m
		if focus == nil {
			m.Sections = nil
			continue
		}
		idx := slices.IndexFunc(m.Sections, func(s Section) bool { return s.Name == *focus })
		if idx < 0 {
			m.Sections = nil
			r.Code = "comparison_unavailable"
			continue
		}
		m.Sections = m.Sections[idx : idx+1]
	}
	if r.Code != "ok" {
		r.Hints = []string{"Check each measurement code and reselect audible picks before staging."}
		return
	}
	if matchable {
		MatchLoudness(rows)
		for i := range rows {
			r.Measurements[i].LoudnessTrim = rows[i].Trim
		}
	}
	if focus != nil {
		base := r.Measurements[0].Sections[0]
		for _, m := range r.Measurements[1:] {
			part := &m.Sections[0]
			// Both sections have the same duration, so their power ratio
			// is also their energy ratio.
			part.Relative = relativeEnergy(part.RMS, base.RMS, part.bandPower(), base.bandPower(), 1)
		}
	}
	r.PlanResult = plan
}
