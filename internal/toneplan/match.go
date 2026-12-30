package toneplan

import (
	"context"
	"math"

	"github.com/mopemope/fretty/internal/config"
)

type matchRequest struct {
	RenderSettings
	FitAmp bool       `json:"fit_amp,omitzero"`
	Locked matchLocks `json:"locked,omitempty"`
	Base   PlanSpec   `json:"base"`
	Target PlanSpec   `json:"target"`
}

func (s RenderSettings) validFit(fitAmp bool) bool {
	return s.validRender() && (!fitAmp || s.AmpKnobDB == nil && s.AmpLevelTrim == nil)
}

type MatchReport struct {
	FitAmp       bool          `json:"fit_amp,omitzero"`
	BeforeRender RenderDetails `json:"before_render,omitzero"`
	AfterRender  RenderDetails `json:"after_render,omitzero"`
	TargetRender RenderDetails `json:"target_render,omitzero"`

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
	return a.m.Code == "ok" && a.m.Crest != nil && a.m.safetyPeak() < 1 && !a.m.WindowLost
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
	cfg, c, err := catalog(ctx, "")
	if err != nil {
		return Failure(err)
	}
	return q.search(ctx, &Resolver{Catalog: c, autoNAMDBu: cfg.Audio.AutoNAMDBu}, dry, w, r)
}

func (q matchRequest) search(ctx context.Context, resolver *Resolver, dry []float32, w diWindows, r Result) Result {
	return q.fit(ctx, resolver, dry, w, r, nil)
}

func (q matchRequest) fit(ctx context.Context, resolver *Resolver, dry []float32, w diWindows, r Result, ref *Reference) Result {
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
	if !confirmedRoles(resolver.Catalog, specs) {
		return Failure(Unknown)
	}
	resolved, presets := resolver.resolvePlans(ctx, specs)
	if resolved.Code != "ok" {
		return resolved
	}
	report := MatchReport{FitAmp: q.FitAmp}
	opts, valid := r.beginPlanMeasurement(q.RenderSettings, resolver.autoNAMDBu, specs)
	if !valid {
		return Failure(Invalid)
	}
	render := func(p config.Preset) matchSignal {
		report.Renders++
		m, bands, _ := opts.renderTake(ctx, p, dry, w)
		m.DelayFrames = q.delayFrames(p.Rig.FX.Delay)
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
	report.BeforeRender, report.AfterRender = original.m.RenderDetails, original.m.RenderDetails
	report.TargetRender = target.m.RenderDetails
	v := toneSettings(base.Rig.Master, base.Rig.Blocks[0].InDB, base.Rig.Gate, q.Base.effects(), q.Base.ampControls())
	control := v.snapshot(q.Base)
	// Work on values. Copying a PlanSpec would alias the saved amp
	// controls between the two directions, the baseline and the winner.
	best := v
	// Compare both directions from the same origin. Only accept measurable
	// improvements. Each render prepares a fresh chain with verified assets.
	var candidate ToneSettings
	type axis struct {
		name  string
		field *int
	}
	standard := []axis{
		{"bass_db", &candidate.Bass},
		{"middle_db", &candidate.Middle},
		{"treble_db", &candidate.Treble},
		{"amp_gain_db", &candidate.Gain},
	}
	var extra []axis
	if q.FitAmp {
		extra = []axis{
			{"gain_db", &candidate.Controls.GainDB},
			{"presence_db", &candidate.Controls.Presence},
			{"resonance_db", &candidate.Controls.Resonance},
		}
	}
	// Finish both default passes first. Refining that same winner costs
	// at most 12 more renders and cannot displace a better default fit.
	for _, pass := range []struct {
		axes []axis
		step int
	}{{standard, 3}, {standard, 1}, {extra, 3}, {extra, 1}} {
		for _, axis := range pass.axes {
			if Locks(q.Locked).conflict(axis.name) != "" {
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
				candidate = origin
				*axis.field += sign * pass.step
				eq, gain, _, _, err := candidate.snapshot(q.Base).Settings()
				if err != nil {
					continue
				}
				amp := &base.Rig.Blocks[0]
				base.Rig.Master, amp.InDB = eq, gain
				amp.AmpGain, amp.AmpTone = candidate.Controls.gain(), candidate.Controls.tone()
				trial := render(base)
				if ctx.Err() != nil {
					return Failure(cancelled)
				}
				if trial.m.Code == "prepare_failed" || trial.m.Code == "processing_failed" {
					return Failure(Unsupported)
				}
				if delta, ok := trial.delta(target); ok && delta.Distance+.01 <= startDistance && delta.Distance < report.After.Distance {
					best, report.After = candidate, delta
					report.AfterRender = trial.m.RenderDetails
				}
			}
		}
	}
	plans := []PlanSpec{control}
	if report.After.Distance < report.Before.Distance {
		plans = append(plans, best.snapshot(q.Base))
		if best.Controls != (AmpControls{}) {
			r.reportPlanAmp()
		}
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
