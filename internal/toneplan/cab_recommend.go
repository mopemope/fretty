package toneplan

import (
	"context"
	"errors"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

// Four references per side give at most the same 16 trials as a raw
// NAM shortlist. The host must confirm the role of every IR first.
const MaxPairAssets = 4

var pairClipped = errors.New("clipped")

type recommendRequest struct {
	Target Target `json:"target"`
	Heads  []Ref  `json:"heads"`
	Cabs   []Ref  `json:"cabs"`
}

func (q recommendRequest) validPairs() bool {
	if q.Heads == nil && q.Cabs == nil {
		return true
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

func (t Target) recommendPairs(ctx context.Context, c *library.Catalog, audio config.Audio, heads, cabs []Ref) Result {
	a := Resolver{Catalog: c}
	dry := evaluationRiff()
	report := &Recommendation{Total: len(heads) * len(cabs)}
	for i, head := range heads {
		for j, cab := range cabs {
			if ctx.Err() != nil {
				return Failure(cancelled)
			}
			match, err := t.measurePair(ctx, &a, audio, head, cab, dry)
			if ctx.Err() != nil {
				return Failure(cancelled)
			}
			report.Examined++
			if err == nil {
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
	r := t.rank(report)
	if r.Count == 0 {
		r.Message = "No usable head and cabinet pair. Check rejected input positions and confirm the current files."
	} else {
		r.NextAction = "select_pair"
		r.Message = "Compare flat Head + cab responses on the same synthetic DI. After choosing a pair, pass its guide object to tone_guide. Scores are relative to this set."
	}
	return r
}

func (t Target) measurePair(ctx context.Context, a *Resolver, audio config.Audio, head, cab Ref, dry []float32) (RecommendedNAM, error) {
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
	ready, err := library.Prepare(preset)
	if err != nil {
		return m, Unsupported
	}
	ready.Mono.SetMuted(false)
	out, err := alignedRender(ctx, ready.Mono, dry)
	if err != nil {
		return m, Unsupported
	}
	var meter levelMeter
	meter.add(out[0], out[1])
	_, m.TruePeak = meter.finish()
	if m.TruePeak >= 1 {
		return m, pairClipped
	}
	m.Features, err = features(out[:]...)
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
	m.Guide = &guideRequest{Amp: &head, Cab: &cab, Style: t.Style, Target: &voice}
	filter := searchFilter{audio: audio}
	p := t.preference(filter.fields(amp), amp.Role, 0)
	m.MetadataScore, m.MetadataMatches = p.points, p.matches
	return m, nil
}
