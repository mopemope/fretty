package toneplan

import (
	"cmp"
	"context"
	"slices"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/recording"
)

type wavRequest struct {
	RenderSettings
	FitAmp      bool       `json:"fit_amp,omitzero"`
	Locked      Locks      `json:"locked,omitempty"`
	Base        *PlanSpec  `json:"base"`
	Bases       []PlanSpec `json:"bases"`
	StartMS     int        `json:"start_ms"`
	EndMS       *int       `json:"end_ms"`
	Source      *string    `json:"source"`
	ReferenceID *string    `json:"reference_id"`
	SelectionID *string    `json:"selection_id"`
}

type WAVMatch struct {
	Candidate  int          `json:"candidate"`
	Code       string       `json:"code"`
	Match      *MatchReport `json:"match,omitempty"`
	PlanResult *Result      `json:"plan_result,omitempty"`
}

func (q wavRequest) valid(dynamic, allowDI bool) bool {
	if !q.validFit(q.FitAmp) || dynamic != (q.ReferenceID != nil) || dynamic && !recording.ValidSelectionID(*q.ReferenceID) ||
		q.SelectionID != nil && (!allowDI || !recording.ValidSelectionID(*q.SelectionID)) ||
		q.Source != nil && *q.Source != "isolated_guitar" && *q.Source != "full_mix" ||
		q.StartMS < 0 || q.StartMS > 29750 || q.EndMS != nil && (*q.EndMS > 30000 || *q.EndMS < q.StartMS+250) {
		return false
	}
	if q.Base != nil {
		return q.Bases == nil && q.Base.Version != 0
	}
	if len(q.Bases) < 2 || len(q.Bases) > 3 {
		return false
	}
	seen := map[string]bool{}
	for _, p := range q.Bases {
		if _, err := p.annotated(); err != nil || !digestPattern.MatchString(p.Amp.SHA) || seen[p.Amp.SHA] || p.Amp.downloaded() || p.Cab != nil && p.Cab.downloaded() {
			return false
		}
		seen[p.Amp.SHA] = true
	}
	return true
}

func badWAV() Result {
	return Result{Version: 1, Code: "invalid_reference_audio", Hints: []string{"Use audible, unclipped audio. Align the DI with the entire reference or the exact selected interval."}}
}

// MatchFiles applies the CLI interval before signal checks. Audio outside
// the chosen section must not change its score or determine its usability.
func MatchFiles(ctx context.Context, path, dryPath string, data []byte) Result {
	var q wavRequest
	if Decode(data, &q) != nil || !q.valid(false, false) {
		return Failure(Invalid)
	}
	planes, err := dsp.ReadReference(path)
	if err != nil {
		return Result{Version: 1, Code: "invalid_reference_audio", Hints: []string{err.Error()}}
	}
	var dry []float32
	if dryPath != "" {
		dry, err = dsp.ReadDI(dryPath)
		if err != nil {
			return Result{Version: 1, Code: "invalid_reference_audio", Hints: []string{"Use a 48 kHz mono dry WAV up to 30 seconds."}}
		}
	}
	return q.measure(ctx, planes, dry)
}

// MatchWAV takes a fixed startup reference or, for an explicitly enabled
// dynamic session, a nil receiver and the current local selection ID.
func (ref *Reference) MatchWAV(ctx context.Context, data []byte, allowDI bool) Result {
	var q wavRequest
	if Decode(data, &q) != nil || !q.valid(ref == nil, allowDI) {
		return Failure(Invalid)
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	var sel *referenceSelection
	var planes [][]float32
	var dry []float32
	var di *DIReport
	if ref == nil {
		var err error
		sel, planes, err = selectedReference(*q.ReferenceID)
		if err != nil {
			return referenceError(err)
		}
	} else if q.StartMS != 0 || q.EndMS != nil || q.SelectionID != nil {
		var digest [32]byte
		var err error
		planes, digest, err = dsp.ReadReferenceWithDigest(ref.path)
		if err != nil || digest != ref.digest {
			return Result{Version: 1, Code: refChanged.Error(), Hints: []string{"Restore the original WAV or restart with a new fixed reference."}}
		}
		if ref.info.Input == "paired_di" {
			if q.SelectionID != nil {
				return Failure(Invalid)
			}
			dry = ref.dry
		}
	}
	if q.SelectionID != nil {
		id, take, err := recording.SelectedDI(*q.SelectionID)
		if err != nil {
			return diError(err)
		}
		di, _ = analyzeDI(take)
		di.ID = id
		if di.TruePeak >= 1 {
			return Result{Version: 1, Code: "di_clipped", DI: di}
		}
		dry = take
	}
	if planes == nil {
		return ref.compare(ctx, q)
	}
	r := q.measure(ctx, planes, dry)
	r.selection = sel
	if r.Code == "ok" || r.Code == "no_comparable_audio" {
		r.DI = di
	}
	return r
}

// Millisecond boundaries map exactly to 48 kHz frames. Crop the DI with
// the target unless the caller already supplied just that interval.
func (q wavRequest) measure(ctx context.Context, planes [][]float32, dry []float32) Result {
	const perMS = recording.Rate / 1000
	n := len(planes[0])
	first, last := q.StartMS*perMS, n
	if q.EndMS != nil {
		last = *q.EndMS * perMS
	}
	if last > n || last-first < recording.Rate/4 {
		return Failure(Invalid)
	}
	if len(dry) == n {
		dry = dry[first:last]
	}
	out := stereo{planes[0][first:last], planes[len(planes)-1][first:last]}
	ref, err := newReference(out, len(planes), dry)
	if err != nil {
		return badWAV()
	}
	ref.info.StartMS = q.StartMS
	if q.ReferenceID != nil {
		ref.info.ID = *q.ReferenceID
	}
	if q.SelectionID != nil {
		ref.info.Input = "selected_di"
	}
	return ref.compare(ctx, q)
}

func (ref Reference) compare(ctx context.Context, q wavRequest) Result {
	ref.info.Source = "unknown"
	if q.Source != nil {
		ref.info.Source = *q.Source
	}
	cfg, c, err := catalog(ctx, "")
	if err != nil {
		return Failure(err)
	}
	resolver := &Resolver{Catalog: c, autoNAMDBu: cfg.Audio.AutoNAMDBu}
	search := func(base PlanSpec) Result {
		return ref.search(ctx, resolver, matchRequest{RenderSettings: q.RenderSettings, Base: base, Locked: q.Locked, FitAmp: q.FitAmp})
	}
	if q.Base != nil {
		return search(*q.Base)
	}
	r := Result{Version: 1, Code: "ok", Reference: &ref.info, Hints: ref.hints()}
	if _, ok := r.beginPlanMeasurement(q.RenderSettings, resolver.autoNAMDBu, q.Bases); !ok {
		return Failure(Invalid)
	}
	var compared []PlanSpec
	for i, base := range q.Bases {
		fit := search(base)
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		if fit.Code == "ok" {
			r.Count++
			if fit.EffectiveRender != nil && fit.EffectiveRender.PerPlanAmp {
				r.reportPlanAmp()
			}
			compared = append(compared, fit.PlanResult.Plans...)
		}
		r.WAVMatches = append(r.WAVMatches, WAVMatch{i + 1, fit.Code, fit.Match, fit.PlanResult})
	}
	if r.Count == 0 {
		r.Code = "no_comparable_audio"
		r.Hints = append(r.Hints, "No usable matches. Check each candidate code, source and input level.")
	}
	// Even with locked IN, different base NAMs may use different trim modes.
	if switchesAutoTrim(compared) {
		r.Hints = append(r.Hints, AutoTrimHint)
	}
	// Stable ties preserve input order. Unusable candidates stay visible last.
	slices.SortStableFunc(r.WAVMatches, func(a, b WAVMatch) int {
		if a.Match == nil && b.Match == nil {
			return 0
		}
		if a.Match == nil {
			return 1
		}
		if b.Match == nil {
			return -1
		}
		return cmp.Compare(a.Match.After.Distance, b.Match.After.Distance)
	})
	return r
}
