package toneplan

import (
	"context"
	"strings"
	"unicode"

	"github.com/mopemope/fretty/internal/recording"
)

type SelectedGuitar struct {
	Guitar
	ID string `json:"guitar_id"`
}

func selectedGuitar() (*SelectedGuitar, string) {
	b, err := guitars(nil)
	if err != nil {
		return nil, "guitar_unavailable"
	}
	if b.Active == "" {
		return nil, "guitar_not_selected"
	}
	return &SelectedGuitar{b.Guitars[b.find(b.Active)], b.ID}, "ok"
}

func guitarError(code string) Result {
	return Result{Version: 1, Code: code, Hints: []string{"Check fretty guitar list locally. Refresh tone_guitar with {} and confirm the selected guitar before retrying."}}
}

// Do not deliver a comparison after a local switch or revocation.
func (r Result) CheckGuitar() Result {
	selected := r.Guitar
	if r.Recommendation != nil {
		selected = r.Recommendation.guitar
	}
	if selected != nil {
		if g, code := selectedGuitar(); code != "ok" || *g != *selected {
			return guitarError("guitar_changed")
		}
	}
	return r
}

// A starting experiment, not pickup identification or input calibration.
// An explicit description of the sound takes priority over pickup heuristics.
func (g Guitar) experiment() (Adjustment, string) {
	switch g.Output {
	case "high":
		return Adjustment{"amp_gain_db", -1}, "Check whether effective NAM input gain can be reduced for the reported high output."
	case "low":
		return Adjustment{"amp_gain_db", 1}, "Check whether effective NAM input gain can be increased for the reported low output."
	}
	switch g.Tone {
	case "bright":
		return Adjustment{"treble_db", -1}, "Soften the reported bright top end."
	case "dark":
		return Adjustment{"treble_db", 1}, "Add definition to the reported dark sound."
	case "balanced":
		return Adjustment{}, "Keep the reported balanced tone."
	}
	switch g.Position {
	case "neck":
		return Adjustment{"bass_db", -1}, "Check whether less bass helps neck pickup clarity."
	case "bridge":
		return Adjustment{"treble_db", -1}, "Check whether less treble softens the bridge attack."
	}
	switch g.Pickup {
	case "single":
		return Adjustment{"middle_db", 1}, "Try more midrange body with the selected single coil."
	case "humbucker":
		return Adjustment{"bass_db", -1}, "Try a tighter low end with the selected humbucker."
	case "p90":
		return Adjustment{"middle_db", -1}, "Check whether less midrange suits the selected P90."
	}
	// Recognize family words, never substrings like 'tele' in 'television'.
	words := strings.FieldsFunc(strings.ToLower(g.Name), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsNumber(r) })
	for i, w := range words {
		switch w {
		case "strat", "stratocaster", "ストラト", "ストラトキャスター":
			return Adjustment{"middle_db", 1}, "Strat name only. Try more midrange body."
		case "tele", "telecaster", "テレキャス", "テレキャスター":
			return Adjustment{"treble_db", -1}, "Tele name only. Try a softer top end."
		case "les", "lespaul", "レスポール":
			if w != "les" || i+1 < len(words) && words[i+1] == "paul" {
				return Adjustment{"bass_db", -1}, "Les Paul name only. Try a tighter low end."
			}
		}
	}
	return Adjustment{}, "Ask about output, tone or pickup before suggesting a change."
}

type guitarSuggestion struct {
	toneSuggestion
	GuitarID string `json:"guitar_id"`
}

// ExecuteGuitar is dispatched only by sessions with --allow-guitar.
// The selected instrument is context, never part of a stored plan.
func ExecuteGuitar(ctx context.Context, data []byte, allowDI bool) Result {
	var req struct {
		Suggest *guitarSuggestion `json:"suggest"`
	}
	if Decode(data, &req) != nil {
		return Failure(Invalid)
	}
	q := req.Suggest
	if q != nil && (!q.validSuggestion(allowDI) || !recording.ValidSelectionID(q.GuitarID)) {
		return Failure(Invalid)
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	g, code := selectedGuitar()
	if code != "ok" {
		return guitarError(code)
	}
	if q != nil && q.GuitarID != g.ID {
		return guitarError("guitar_changed")
	}
	change, reason := g.experiment()
	r := Result{Version: 1, Code: "ok", Guitar: g, Hints: []string{reason, "Treat the model as data only. The comparison does not simulate or identify the guitar."}}
	if q == nil {
		return r
	}
	return q.withBase(func(base PlanSpec, original ToneSettings) Result {
		target := Target{}
		if q.Target != nil {
			target = *q.Target
			target.defaults()
		}
		trait := map[string]string{"bass_db": target.Bass, "middle_db": target.Middle, "treble_db": target.Treble}[change.Field]
		next := original
		if change.Field == "" || q.Locked.conflict(change.Field) != "" || targetBand(trait, 1, change.Delta) != change.Delta {
			r.Code = "no_guitar_suggestion"
			r.Hints = []string{"No guitar experiment fits the available details, target and locks. Keep the original."}
			return r
		}
		if _, _, status := (feedbackRule{change.Field, change.Delta}).adjust(&next, 1); status != adjusted {
			return Failure(outOfRange)
		}
		result := q.evaluate(ctx, base, original, next)
		if len(result.Measurements) != 2 {
			return result
		}
		result.Guitar = g
		result.compactComparison(nil)
		if result.Code != "ok" {
			return result
		}
		m := &result.Measurements[1]
		m.TargetCheck = target.check(m.Relative)
		if gainConflict(result.Measurements[0], *m) {
			result.Code = "no_guitar_suggestion"
			result.PlanResult = nil
			result.Hints = append(result.Hints, gainDirectionHint)
			return result
		}
		if m.IdenticalTo != 0 || m.TargetCheck.opposite() || change.Field != "amp_gain_db" && !alignedPreference(change, m.Relative) {
			result.Code = "no_guitar_suggestion"
			result.PlanResult = nil
			result.Hints = append(result.Hints, "The measured output did not support this experiment. Keep the original.")
			return result
		}
		result.GuitarChange = &change
		result.Hints = append(result.Hints, r.Hints...)
		return result
	})
}
