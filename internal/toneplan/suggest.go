package toneplan

import (
	"context"

	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

type toneSuggestion struct {
	feedbackSource
	Target *Target `json:"target"`
	ID     *string `json:"selection_id"`
}

func (q toneSuggestion) validSuggestion(allowDI bool) bool {
	return q.valid() && (q.ID == nil || allowDI && recording.ValidSelectionID(*q.ID)) && (q.Target == nil || q.Target.valid())
}

// ExecuteProfile is only dispatched by profile-enabled MCP sessions. Keep
// summary-only calls and CLI access independent of any plan or DI selection.
func ExecuteProfile(ctx context.Context, data []byte, allowDI bool) Result {
	var request struct {
		Suggest *toneSuggestion `json:"suggest"`
	}
	if Decode(data, &request) != nil {
		return Failure(Invalid)
	}
	q := request.Suggest
	if q == nil {
		return ProfileResult(data)
	}
	if !q.validSuggestion(allowDI) {
		return Failure(Invalid)
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	return q.withBase(func(base PlanSpec, original ToneSettings) Result {
		profile, err := library.ReadToneProfile()
		if err != nil {
			return Result{Version: 1, Code: "profile_unavailable"}
		}
		target := Target{}
		if q.Target != nil {
			target = *q.Target
			target.defaults()
		}
		change, next := q.choose(profile, target, original)
		if change == nil {
			return Result{Version: 1, Code: "no_profile_suggestion", Profile: &profile, Hints: []string{"No clear EQ trend fits the target, locks and available range. Ask the player what to change."}}
		}
		r := q.evaluate(ctx, base, original, next)
		if len(r.Measurements) != 2 {
			return r
		}
		r.Profile = &profile
		r.compactComparison(nil)
		if r.Code != "ok" {
			return r
		}
		m := &r.Measurements[1]
		m.TargetCheck = target.check(m.Relative)
		// A cut in one band can raise another relative to overall RMS.
		if !alignedPreference(*change, m.Relative) || m.TargetCheck.opposite() {
			r.Code = "no_profile_suggestion"
			r.PlanResult = nil
			r.Hints = append(r.Hints, "The measured balance did not support the preference and target together. Keep the original.")
			return r
		}
		r.ProfileChange = change
		r.Hints = append(r.Hints, "Compare this 1 dB experiment against the original. Blind choices can reflect several differences at once.")
		return r
	})
}

func (q toneSuggestion) evaluate(ctx context.Context, base PlanSpec, original, next ToneSettings) Result {
	plans := []PlanSpec{original.snapshot(base), next.snapshot(base)}
	if q.ID != nil {
		di := diRequest{RenderSettings: q.RenderSettings, ID: *q.ID, Mode: "settings", Plans: plans, feedback: true}
		if !di.valid() {
			return Failure(Invalid)
		}
		return withSelectedDI(ctx, di.ID, func(dry []float32, w diWindows, input Result) Result {
			return di.evaluate(ctx, dry, w, input)
		})
	}
	cfg, c, err := catalog(ctx, "")
	if err != nil && err != NoMatch {
		return Failure(err)
	}
	return (&Resolver{Catalog: c, autoNAMDBu: cfg.Audio.AutoNAMDBu}).evaluateWith(ctx, plans, q.RenderSettings)
}

// Rank eligible bands by the excess of supporting over opposing votes.
// Ties keep bass, middle, treble order. Crest is not an EQ control.
func (q toneSuggestion) choose(p library.ToneProfile, target Target, original ToneSettings) (*Adjustment, ToneSettings) {
	var best *Adjustment
	var next ToneSettings
	margin := 0
	for _, band := range []struct {
		field, trait string
		pref         library.Preference
	}{
		{"bass_db", target.Bass, p.Low},
		{"middle_db", target.Middle, p.Middle},
		{"treble_db", target.Treble, p.High},
	} {
		if q.Locked.conflict(band.field) != "" {
			continue
		}
		delta := 1
		switch band.pref.Trend {
		case "lower":
			delta = -1
		case "higher":
		default:
			continue
		}
		votes := (band.pref.Higher - band.pref.Lower) * delta
		if votes <= margin || targetBand(band.trait, 1, delta) != delta {
			continue
		}
		v := original
		if _, _, status := (feedbackRule{band.field, delta}).adjust(&v, 1); status != adjusted {
			continue
		}
		best = &Adjustment{Field: band.field, Delta: delta}
		margin, next = votes, v
	}
	return best, next
}

func (check *TargetCheck) opposite() bool {
	return check != nil && (check.Bass == "opposite" || check.Middle == "opposite" || check.Treble == "opposite")
}

func alignedPreference(a Adjustment, d *ToneDelta) bool {
	if d == nil {
		return false
	}
	var change *float64
	switch a.Field {
	case "bass_db":
		change = d.Low
	case "middle_db":
		change = d.Mid
	case "treble_db":
		change = d.High
	}
	return change != nil && *change*float64(a.Delta) > 0
}
