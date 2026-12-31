package toneplan

import (
	"context"
	"errors"
	"math"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

// Four references per side give at most the same 16 trials as a raw
// NAM shortlist. The host must confirm the role of every IR first.
const MaxPairAssets = 4

var pairClipped = errors.New("clipped")

// CabLevels use the same latency-aligned performance as the features.
// A perfect null has no finite dB value. A silent channel has no correlation.
type CabLevels struct {
	RMS         float64  `json:"rms"`
	MonoRMS     float64  `json:"mono_rms"`
	MonoDB      *float64 `json:"mono_db,omitempty"`
	Correlation *float64 `json:"correlation,omitempty"`
	Opposed     bool     `json:"negative_correlation"`
	Cancelled   bool     `json:"mono_cancelled"`
	VsTopDB     float64  `json:"vs_top_rms_db"`
}

func cabLevels(m Measurement) *CabLevels {
	v := &CabLevels{RMS: m.level(), MonoRMS: m.MonoRMS, Correlation: m.Correlation, Opposed: m.Opposed, Cancelled: m.MonoRMS == 0}
	if !v.Cancelled {
		v.MonoDB = m.MonoDB()
	}
	return v
}

type recommendRequest struct {
	SelectionID *string `json:"selection_id,omitzero"`
	GuitarID    *string `json:"guitar_id,omitzero"`
	UseProfile  *bool   `json:"use_profile,omitzero"`
	RequireMono *bool   `json:"require_mono,omitzero"`
	RenderSettings
	Target Target `json:"target"`
	Heads  []Ref  `json:"heads"`
	Cabs   []Ref  `json:"cabs"`
}

func (q recommendRequest) validPairs() bool {
	if q.Heads == nil && q.Cabs == nil {
		return q.RequireMono == nil
	}
	valid := func(refs []Ref, role string) bool {
		if len(refs) == 0 || len(refs) > MaxPairAssets {
			return false
		}
		seen := map[string]bool{}
		for _, ref := range refs {
			if ref.Role != role || !digestPattern.MatchString(ref.ID) || !digestPattern.MatchString(ref.SHA) || seen[ref.SHA] {
				return false
			}
			seen[ref.SHA] = true
		}
		return true
	}
	return valid(q.Heads, "amp_head") && valid(q.Cabs, "cab")
}

// Positions are one-based in the two input lists. Do not surface file
// paths or arbitrary errors from a failed resolution or render.
type RejectedPair struct {
	Head int    `json:"head"`
	Cab  int    `json:"cab"`
	Code string `json:"code"`
}

func (t ranker) recommendPairs(ctx context.Context, c *library.Catalog, audio config.Audio, q recommendRequest) Result {
	a := Resolver{Catalog: c}
	opts := q.RenderSettings.context(audio.AutoNAMDBu)
	opts.take = t.take
	heads, cabs := q.Heads, q.Cabs
	report := &Recommendation{Total: len(heads) * len(cabs), RequireMono: q.RequireMono != nil && *q.RequireMono}
	for i, head := range heads {
		for j, cab := range cabs {
			if ctx.Err() != nil {
				return Failure(cancelled)
			}
			match, err := t.measurePair(ctx, &a, audio, head, cab, opts)
			if ctx.Err() != nil {
				return Failure(cancelled)
			}
			report.Examined++
			if err == nil {
				// Filter before the peer-relative score and top-three cutoff.
				if report.RequireMono && match.CabLevels.Cancelled {
					report.Skipped++
					report.Rejected = append(report.Rejected, RejectedPair{i + 1, j + 1, "mono_cancelled"})
					continue
				}
				report.Matches = append(report.Matches, match)
				continue
			}
			code := Failure(err).Code
			if err == pairClipped {
				report.Clipped++
				code = pairClipped.Error()
			} else {
				report.Skipped++
				if err == noSignal {
					code = noSignal.Error()
				}
			}
			report.Rejected = append(report.Rejected, RejectedPair{i + 1, j + 1, code})
		}
	}
	r := t.rank(report, opts)
	var cancelledMono, partialLoss bool
	for _, match := range report.Matches {
		levels := match.CabLevels
		levels.VsTopDB = 20 * math.Log10(levels.RMS/report.Matches[0].CabLevels.RMS)
		cancelledMono = cancelledMono || levels.Cancelled
		partialLoss = partialLoss || (levels.Opposed && !levels.Cancelled)
	}
	if cancelledMono {
		r.Hints = append(r.Hints, "A listed pair cancels completely in mono. Check cab_levels and repeat with require_mono=true for mono playback.")
	}
	if partialLoss {
		r.Hints = append(r.Hints, "Negative L/R correlation. Check cab_levels.mono_db for level loss in mono.")
	}
	if r.Count == 0 {
		r.Message = "No usable head and cabinet pair. Check rejected input positions and confirm the current files."
	} else {
		r.NextAction = "select_pair"
		r.Message = "Compare flat Head + cab responses on the same input. After choosing a pair, pass its guide object to tone_guide. Scores are relative to this set."
	}
	return r
}

func (t Target) measurePair(ctx context.Context, a *Resolver, audio config.Audio, head, cab Ref, opts renderContext) (RecommendedNAM, error) {
	var m RecommendedNAM
	amp, _, err := a.referencedEntry(ctx, head, "nam")
	if err != nil {
		return m, err
	}
	ir, _, err := a.referencedEntry(ctx, cab, "ir")
	if err != nil {
		return m, err
	}
	preset, err := a.Resolve(ctx, PlanSpec{Version: 1, Amp: head, Cab: &cab}, config.Preset{})
	if err != nil {
		return m, err
	}
	m.Profile, m.CabLevels, err = opts.profile(ctx, preset)
	if m.clipped() {
		return m, pairClipped
	}
	if err != nil {
		return m, err
	}
	m.Asset, err = candidate(amp, safeField(amp.Name, audio), audio)
	if err != nil {
		return m, err
	}
	cabinet, err := candidate(ir, safeField(ir.Name, audio), audio)
	if err != nil {
		return m, err
	}
	m.Asset.Role, cabinet.Role = head.Role, cab.Role
	m.Cab = &cabinet
	// Forward only the controls needed for voicing, not reference labels.
	voice := Target{Style: t.Style, Gain: t.Gain, Bass: t.Bass, Middle: t.Middle, Treble: t.Treble}
	m.Guide = &guideRequest{RenderSettings: opts.request, Amp: &head, Cab: &cab, Style: t.Style, Target: &voice}
	filter := searchFilter{audio: audio}
	p := t.preference(filter.fields(amp), amp.Role, 0)
	m.MetadataScore, m.MetadataMatches = p.points, p.matches
	return m, nil
}
