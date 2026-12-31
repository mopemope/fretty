package toneplan

import (
	"cmp"
	"context"
	"math"
	"slices"
	"strings"
	"unicode"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

type Recommendation struct {
	guitar      *SelectedGuitar
	GuitarBias  *BandPreference  `json:"guitar_bias,omitempty"`
	ProfileBias *BandPreference  `json:"profile_bias,omitempty"`
	RequireMono bool             `json:"require_mono,omitzero"`
	Rejected    []RejectedPair   `json:"rejected,omitempty"`
	Total       int              `json:"total"`
	Examined    int              `json:"examined"`
	Skipped     int              `json:"skipped"`
	Clipped     int              `json:"clipped"`
	Matches     []RecommendedNAM `json:"matches"`
}

type RecommendedNAM struct {
	GuitarScore  float64 `json:"guitar_score,omitzero"`
	ProfileScore float64 `json:"profile_score,omitzero"`
	Profile
	CabLevels       *CabLevels    `json:"cab_levels,omitempty"`
	Cab             *Asset        `json:"cab,omitempty"`
	Guide           *guideRequest `json:"guide,omitempty"`
	MetadataMatches []string      `json:"metadata_matches"`
	MetadataScore   int           `json:"metadata_score"`
	ResponseScore   float64       `json:"response_score"`
	Score           float64       `json:"score"`
}

type preference struct {
	row     int
	points  int
	matches []string
}

// Token boundaries keep "unclean" out of the clean matches. Separate
// punctuation and common filename delimiters before matching phrases.
func metadataPhrase(s string) string {
	return " " + strings.Join(strings.FieldsFunc(normalized(s), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r)
	}), " ") + " "
}

func (t Target) preference(fields []string, role string, row int) preference {
	p := preference{row: row}
	text := metadataPhrase(strings.Join(fields, " "))
	match := func(s string) bool {
		term := metadataPhrase(s)
		return term != "  " && strings.Contains(text, term)
	}
	add := func(name string, n int) {
		p.points += n
		p.matches = append(p.matches, name)
	}
	for _, term := range t.AmpTerms {
		if match(term) {
			add("amp_terms", 6)
			break
		}
	}
	if match(t.Style) {
		add("style", 4)
	}
	switch t.Gain {
	case "high":
		if match("high gain") || match("distortion") || match("metal") {
			add("gain", 2)
		}
	case "crunch":
		if match("crunch") || match("overdrive") {
			add("gain", 2)
		}
	case "clean":
		if match("clean") {
			add("gain", 2)
		}
	}
	if t.PreferredRole != "" && t.PreferredRole == role {
		add("preferred_role", 2)
	}
	return p
}

// Metadata alone breaks ties in the fast guide. The measured tool uses
// the same ordering to bound work before opening any NAM for inference.
func (t Target) shortlist(ctx context.Context, c *library.Catalog, audio config.Audio) []preference {
	filter := searchFilter{audio: audio}
	var order []preference
	for i, e := range c.Entries {
		if ctx.Err() != nil {
			return nil
		}
		if e.Kind == "nam" {
			order = append(order, t.preference(filter.fields(e), e.Role, i))
		}
	}
	slices.SortStableFunc(order, func(a, b preference) int { return cmp.Compare(b.points, a.points) })
	return order
}

// Compare only within a cabinet role. These are relative preferences
// among the shortlist, not calibrated artist spectra or gain estimates.
func (t Target) response(x Features, peers []RecommendedNAM, role string) float64 {
	var sum float64
	var n int
	for _, p := range peers {
		if p.Asset.Role != role {
			continue
		}
		y := p.rankingFeatures()
		trait := func(value, negative, positive string, delta float64) {
			switch value {
			case negative:
				sum -= math.Max(-3, math.Min(3, delta))
			case positive:
				sum += math.Max(-3, math.Min(3, delta))
			default:
				return
			}
			n++
		}
		trait(t.Bass, "tight", "full", ((x.Low-y.Low)+(x.PalmLow-y.PalmLow))/2)
		trait(t.Middle, "scooped", "forward", x.Mid-y.Mid)
		trait(t.Treble, "smooth", "bright", x.High-y.High)
		// Every candidate shares the input windows. Unavailable traits
		// must not count in the denominator, even as zero differences.
		if p.Performance == nil {
			trait(t.Attack, "soft", "sharp", x.Crest-y.Crest)
		}
		if p.Performance == nil || p.Performance.Contrast != nil {
			trait(t.Dynamics, "compressed", "responsive", x.Picking-y.Picking)
		}
		if p.Performance == nil {
			trait(t.Sustain, "short", "long", x.Sustain-y.Sustain)
		}
	}
	if n == 0 {
		return 0
	}
	return sum / float64(n)
}

func (t ranker) recommend(ctx context.Context, c *library.Catalog, audio config.Audio, request RenderSettings) Result {
	opts := request.context(audio.AutoNAMDBu)
	opts.take = t.take
	order := t.shortlist(ctx, c, audio)
	var set NAMSet
	for i, p := range order {
		set.Add(i, c.Entries[p.row])
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	if set.Len() == 0 {
		return Failure(NoMatch)
	}
	report := &Recommendation{Total: set.Len()}
	for i := 0; i < min(SimilarPage, set.Len()); i++ {
		profile, index, err := set.measure(ctx, i, audio, opts)
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		report.Examined++
		if err != nil {
			report.Skipped++
			continue
		}
		if profile.clipped() {
			report.Clipped++
			continue
		}
		p := order[index]
		report.Matches = append(report.Matches, RecommendedNAM{Profile: profile, MetadataScore: p.points, MetadataMatches: p.matches})
	}
	return t.rank(report, opts)
}

func (t ranker) rank(report *Recommendation, opts renderContext) Result {
	report.guitar, report.GuitarBias, report.ProfileBias = t.guitar, t.guitarBias, t.profileBias
	for i := range report.Matches {
		m := &report.Matches[i]
		m.ResponseScore = t.response(m.rankingFeatures(), report.Matches, m.Asset.Role)
		m.GuitarScore = t.guitarBias.score(*m, report.Matches)
		m.ProfileScore = t.profileBias.score(*m, report.Matches)
		m.Score = float64(m.MetadataScore) + m.ResponseScore + m.GuitarScore + m.ProfileScore
	}
	slices.SortStableFunc(report.Matches, func(a, b RecommendedNAM) int { return cmp.Compare(b.Score, a.Score) })
	report.Matches = report.Matches[:min(3, len(report.Matches))]
	r := guidance("candidates", "select_model", "Use recommendation.matches to compare metadata and relative NAM responses. Confirm the choice and cabinet role, then pass the amp and original target to tone_guide. Scores are heuristic.")
	opts.report(&r)
	if r.Render != nil {
		r.Hints = append(r.Hints, "Repeat render options with the selected amp in tone_guide, never in tone_prepare.")
	}
	r.Count = len(report.Matches)
	r.Recommendation = report
	r.HasMore = report.Total > report.Examined || report.Examined-report.Skipped-report.Clipped > r.Count
	if report.Total > report.Examined {
		r.Hints = append(r.Hints, "Only the metadata shortlist was measured. Refine amp_terms to change it.")
	}
	if r.Count > 0 && report.Matches[0].Score <= 0 {
		r.Hints = append(r.Hints, "Weak evidence. No positive score. Ask for more gear or tone details before choosing.")
	}
	if r.Count == 0 {
		r.Status, r.NextAction, r.Message = "no_comparable_audio", "check_assets", "No usable NAM in the shortlist. Check skipped and clipped counts or try other amp terms."
	}
	return r
}
