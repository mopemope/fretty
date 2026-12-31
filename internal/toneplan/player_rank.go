package toneplan

import (
	"context"

	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

// RankingAccess comes only from the server session. CLI recommendations
// use zero permissions. Permission alone never selects personal data.
type RankingAccess struct{ Guitar, Profile, DI bool }

type ranker struct {
	Target
	take                    *rankTake
	guitar                  *SelectedGuitar
	guitarBias, profileBias *BandPreference
}

// BandPreference describes ranking directions, never EQ or gain settings.
type BandPreference struct {
	Bass   string `json:"bass,omitempty"`
	Middle string `json:"middle,omitempty"`
	Treble string `json:"treble,omitempty"`
}

func (b *BandPreference) score(m RecommendedNAM, peers []RecommendedNAM) float64 {
	if b == nil {
		return 0
	}
	// response bounds each trait at ±3, so each source contributes at most half a point.
	return (Target{Bass: b.Bass, Middle: b.Middle, Treble: b.Treble}).response(m.rankingFeatures(), peers, m.Asset.Role) / 6
}

func (a RankingAccess) Recommend(ctx context.Context, data []byte) Result {
	var q recommendRequest
	if Decode(data, &q) != nil || !q.validPairs() || !q.validRender() || !q.Target.valid() ||
		q.SelectionID != nil && (!a.DI || !recording.ValidSelectionID(*q.SelectionID)) ||
		q.GuitarID != nil && (!a.Guitar || !recording.ValidSelectionID(*q.GuitarID)) || q.UseProfile != nil && !a.Profile {
		return InvalidRequest("recommend")
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	q.Target.defaults()
	t := ranker{Target: q.Target}
	var experiment Adjustment
	if q.GuitarID != nil {
		g, code := selectedGuitar()
		if code != "ok" {
			return guitarError(code)
		}
		if g.ID != *q.GuitarID {
			return guitarError("guitar_changed")
		}
		t.guitar = g
		// Output affects the later IN experiment. Do not equate pickup output
		// with the loudness of a capture or silently change the input level.
		instrument := g.Guitar
		instrument.Output = ""
		experiment, _ = instrument.experiment()
		t.guitarBias = new(BandPreference)
	}
	var profile library.ToneProfile
	if q.UseProfile != nil && *q.UseProfile {
		var err error
		profile, err = library.ReadToneProfile()
		if err != nil {
			return Result{Version: 1, Code: "profile_unavailable"}
		}
		t.profileBias = new(BandPreference)
	}
	t.setPreferences(experiment, profile)
	if q.SelectionID != nil {
		return withSelectedDI(ctx, *q.SelectionID, func(dry []float32, w diWindows, input Result) Result {
			t.take = &rankTake{dry, w}
			r := t.search(ctx, q)
			if r.Recommendation != nil {
				r.DI = input.DI
				r.Hints = append(input.Hints, r.Hints...)
				r.Hints = append(r.Hints, "Ranked on selected DI using whole-take band balance and available contrast. No attack or sustain score. Guide and staging use synthetic input.")
			}
			return r
		})
	}
	return t.search(ctx, q)
}

func (t ranker) search(ctx context.Context, q recommendRequest) Result {
	kind := "nam"
	if q.Heads != nil {
		kind = ""
	}
	cfg, c, err := catalog(ctx, kind)
	if err != nil {
		return Failure(err)
	}
	if q.Heads != nil {
		return t.recommendPairs(ctx, c, cfg.Audio, q)
	}
	return t.recommend(ctx, c, cfg.Audio, q.RenderSettings)
}

func (t ranker) setPreferences(g Adjustment, p library.ToneProfile) {
	// Reserve every requested band (including balanced and style defaults).
	// On an open band, guitar compensation precedes the aggregate vote.
	for _, b := range []struct {
		field, trait, lower, higher, trend string
		set                                func(*BandPreference, string)
	}{
		{"bass_db", t.Bass, "tight", "full", p.Low.Trend, func(v *BandPreference, s string) { v.Bass = s }},
		{"middle_db", t.Middle, "scooped", "forward", p.Middle.Trend, func(v *BandPreference, s string) { v.Middle = s }},
		{"treble_db", t.Treble, "smooth", "bright", p.High.Trend, func(v *BandPreference, s string) { v.Treble = s }},
	} {
		if b.trait != "" {
			continue
		}
		if g.Field == b.field {
			value := b.higher
			if g.Delta < 0 {
				value = b.lower
			}
			b.set(t.guitarBias, value)
		} else if b.trend == "lower" {
			b.set(t.profileBias, b.lower)
		} else if b.trend == "higher" {
			b.set(t.profileBias, b.higher)
		}
	}
}
