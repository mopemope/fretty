package toneplan

import (
	"context"
	"math"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

type matchRequest struct {
	Locked Locks    `json:"locked,omitempty"`
	Base   PlanSpec `json:"base"`
	Target PlanSpec `json:"target"`
}

type MatchReport struct {
	Reference *ReferenceInfo `json:"reference_wav,omitempty"`
	Before    MatchDelta     `json:"before"`
	After     MatchDelta     `json:"after"`
	Renders   int            `json:"renders"`
}

// Signed differences are candidate minus target. RMS is informational only.
type MatchDelta struct {
	Distance float64 `json:"distance_db"`
	RMS      float64 `json:"rms_db"`
	Low      float64 `json:"low_balance_db"`
	Mid      float64 `json:"mid_balance_db"`
	High     float64 `json:"high_balance_db"`
	Crest    float64 `json:"crest_db"`
}

type matchSignal struct {
	m     Measurement
	bands [3]float64
}

func (a matchSignal) usable() bool {
	return a.m.Code == "ok" && a.m.Crest != nil && a.m.TruePeak < 1 && !a.m.WindowLost
}

func (a matchSignal) delta(b matchSignal) (MatchDelta, bool) {
	if !a.usable() || !b.usable() {
		return MatchDelta{}, false
	}
	d := relativeEnergy(a.m.level(), b.m.level(), a.bands, b.bands, 1)
	if d == nil || d.Low == nil || d.Mid == nil || d.High == nil {
		return MatchDelta{}, false
	}
	v := MatchDelta{RMS: d.RMS, Low: *d.Low, Mid: *d.Mid, High: *d.High, Crest: *a.m.Crest - *b.m.Crest}
	v.Distance = math.Sqrt((v.Low*v.Low + v.Mid*v.Mid + v.High*v.High + v.Crest*v.Crest) / 4)
	return v, true
}

func (q matchRequest) run(ctx context.Context, dry []float32, w diWindows, r Result) Result {
	_, c, err := catalog(ctx, "")
	if err != nil {
		return Failure(err)
	}
	return q.search(ctx, c, dry, w, r)
}

func (q matchRequest) search(ctx context.Context, c *library.Catalog, dry []float32, w diWindows, r Result) Result {
	return q.fit(ctx, c, dry, w, r, nil)
}

func (q matchRequest) fit(ctx context.Context, c *library.Catalog, dry []float32, w diWindows, r Result, ref *Reference) Result {
	specs := []PlanSpec{q.Base}
	if ref == nil {
		specs = append(specs, q.Target)
	}
	for _, s := range specs {
		if s.Amp.downloaded() || s.Cab != nil && s.Cab.downloaded() {
			return Failure(Invalid)
		}
	}
	if ref == nil && q.Base.Amp.SHA != "" && q.Base.Amp.SHA == q.Target.Amp.SHA && q.Base.Amp.Role != q.Target.Amp.Role {
		return Failure(Unknown)
	}
	if !confirmedRoles(c, specs) {
		return Failure(Unknown)
	}
	resolver := Resolver{Catalog: c}
	resolved, presets := resolver.resolvePlans(ctx, specs)
	if resolved.Code != "ok" {
		return resolved
	}
	var report MatchReport
	opts := renderContext{EffectiveRender: (RenderSettings{}).effective()}
	render := func(p config.Preset) matchSignal {
		report.Renders++
		m, bands, _ := opts.renderTake(ctx, p, dry, w)
		return matchSignal{m, bands}
	}
	base := presets[0]
	original := render(base)
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	var target matchSignal
	if ref == nil {
		target = render(presets[1])
	} else {
		target = ref.target
		report.Reference = new(ref.info)
	}

	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	before, ok := original.delta(target)
	if !ok {
		r.Code = "no_comparable_audio"
		r.Hints = append(r.Hints, "Check base and target for silence, lost playing dynamics, missing bands or true peaks at or above full scale.")
		return r
	}
	report.Before, report.After = before, before
	v := toneSettings(base.Rig.Master, base.Rig.Blocks[0].InDB, base.Rig.Gate, q.Base.effects())
	control := v.snapshot(q.Base)
	best := control
	// Compare both directions from the same origin. Only accept measurable
	// improvements. Each render prepares a fresh chain with verified assets.
	for _, step := range []int{3, 1} {
		for axis, name := range [...]string{"bass_db", "middle_db", "treble_db", "amp_gain_db"} {
			if q.Locked.conflict(name) != "" {
				continue
			}
			if report.After.Distance < .01 {
				break
			}
			origin, startDistance := best, report.After.Distance
			for _, sign := range []int{-1, 1} {
				if ctx.Err() != nil {
					return Failure(cancelled)
				}
				candidate := origin
				fields := [...]*int{&candidate.Bass, &candidate.Middle, &candidate.Treble, &candidate.Gain}
				*fields[axis] += sign * step
				eq, gain, _, _, err := candidate.Settings()
				if err != nil {
					continue
				}
				base.Rig.Master, base.Rig.Blocks[0].InDB = eq, gain
				trial := render(base)
				if ctx.Err() != nil {
					return Failure(cancelled)
				}
				if trial.m.Code == "prepare_failed" || trial.m.Code == "processing_failed" {
					return Failure(Unsupported)
				}
				if delta, ok := trial.delta(target); ok && delta.Distance+.01 <= startDistance && delta.Distance < report.After.Distance {
					best, report.After = candidate, delta
				}
			}
		}
	}
	plans := []PlanSpec{control}
	if report.After.Distance < report.Before.Distance {
		plans = append(plans, best)
	} else {
		r.Hints = append(r.Hints, "Keep the original settings. No measurable improvement found.")
	}
	plan, _ := resolver.resolvePlans(ctx, plans)
	if plan.Code != "ok" {
		return plan
	}
	r.Hints = append(r.Hints, plan.Hints...)
	plan.Hints = nil
	r.Count, r.PlanResult, r.Match = plan.Count, &plan, &report
	return r
}
