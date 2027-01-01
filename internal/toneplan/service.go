package toneplan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

// InvalidRequest keeps transport-level rejections in the operation's wire format.
func InvalidRequest(operation string) Result {
	r := Failure(Invalid)
	switch operation {
	case "feedback":
		r.Hints = []string{"Choose one base, batch and stage_slot, or a user-supplied edit_id. Use 1–3 distinct issues on different controls. Clarify conflicting or ambiguous feedback."}
	case "target", "recommend":
		r.Hints = []string{"Choose a supported style and short, path-free labels. For tone_recommend send target, optionally with both heads and cabs containing 1–4 distinct confirmed local references each."}
	case "fx":
		r.Hints = []string{"Select a base or batch and stage_slot, then supply a tone_target target or 1–2 complete variants. Only include a confirmed room reference for the requested room or reverb role. Use {} in variants for dry."}
	case "similar":
		r.Hints = []string{"Use reference with only id and sha256 from a local NAM search, a supported goal and limit 1–5."}
	case "guide", "prepare":
		return guideError(Invalid, "check_request", "Check the target, matching style, query and confirmed references. Render options require tone_guide with an amp and are not accepted by tone_prepare.")
	case "compare":
		r.Hints = []string{"Choose two or three picks, reference first. Each needs one base plan or a batch and stage_slot.",
			"Omit focus or choose one of " + strings.Join(FocusSections(), ", ") + "."}
	case "history":
		r.Hints = []string{fmt.Sprintf("Use an empty object for recent sets or specify a limit from 1 to %d.", MaxHistoryLimit)}
	}
	return r
}

// Execute is the read-only JSON boundary shared by the CLI and stdio tools.
// Configuration always comes from the user's local settings.
func Execute(ctx context.Context, operation string, data []byte) Result {
	var q Query
	var fx fxRequest
	var refinement Refinement
	var shape shapeRequest
	var comparison compareRequest
	var feedback feedbackRequest
	var req struct {
		Plans []PlanSpec `json:"plans"`
	}
	var shared struct {
		RenderSettings
		EditID string `json:"edit_id"`
	}
	var evaluation struct {
		RenderSettings
		Hints   []string   `json:"hints"`
		Version int        `json:"version"`
		Count   int        `json:"count"`
		Code    string     `json:"code"`
		Plans   []PlanSpec `json:"plans"`
	}
	switch operation {
	case "target":
		return targetRequest(ctx, data)
	case "recommend":
		return (RankingAccess{}).Recommend(ctx, data)
	case "fx":
		if Decode(data, &fx) != nil || !fx.valid() {
			return InvalidRequest("fx")
		}
	case "match":
		var req matchRequest
		if Decode(data, &req) != nil || !req.validFit(req.FitAmp) || req.Base.Version == 0 || req.Target.Version == 0 {
			return Failure(Invalid)
		}
		return req.run(ctx, evaluationRiff(), diWindows{}, Result{Version: 1, Code: "ok"})
	case "similar":
		return similar(ctx, data)
	case "history":
		return history(ctx, data)
	case "feedback":
		if Decode(data, &feedback) != nil || !feedback.valid() {
			return InvalidRequest(operation)
		}
	case "compare":
		if Decode(data, &comparison) != nil || !comparison.valid() {
			return InvalidRequest(operation)
		}
	case "discover", "downloads":
		return discovery(ctx, operation, data)
	case "prepare":
		return guide(ctx, data, true)
	case "guide":
		return Guide(ctx, data)
	case "search":
		if Decode(data, &q) != nil {
			return Failure(Invalid)
		}
	case "plan":
		if Decode(data, &req) != nil {
			return Failure(Invalid)
		}
		for _, s := range req.Plans {
			if (s.Version != 1 && s.Version != 3 && s.Version != 4 && s.Version != 5) || s.Steps != nil || s.Style != "" || s.Variant != "" {
				return Failure(Invalid)
			}
		}
	case "refine":
		if Decode(data, &refinement) != nil {
			return Failure(Invalid)
		}
	case "shape":
		if Decode(data, &shape) != nil {
			return Failure(Invalid)
		}
		var err error
		refinement, err = shape.refinement()
		if err != nil {
			return Failure(err)
		}
	case "evaluate", "stage":
		if Decode(data, &evaluation) != nil {
			// A shared edit is a separate read-only request. Decode strictly so
			// even zero-valued plan-result fields cannot be mixed with its ID.
			if operation != "evaluate" || Decode(data, &shared) != nil || !editID.MatchString(shared.EditID) || !shared.validRender() {
				return Failure(Invalid)
			}
			break
		}
		if evaluation.Version != 1 || evaluation.Code != "ok" || evaluation.Count != len(evaluation.Plans) {
			return Failure(Invalid)
		}
		if h := evaluation.Hints; h != nil && (len(h) != 1 || h[0] != AutoTrimHint || !switchesAutoTrim(evaluation.Plans)) {
			return Failure(Invalid)
		}
		if !evaluation.validRender() || operation == "stage" && evaluation.RenderSettings != (RenderSettings{}) {
			return Failure(Invalid)
		}
	default:
		return Failure(Invalid)
	}
	cfg, c, err := catalog(ctx, q.Kind)
	// A missing library still permits a plan made entirely from Downloads.
	// A regular reference against a nil catalog retains the NoMatch result.
	if err != nil && (err != NoMatch || operation == "search") {
		return Failure(err)
	}
	resolver := &Resolver{Catalog: c, autoNAMDBu: cfg.Audio.AutoNAMDBu}
	if operation == "evaluate" || operation == "stage" {
		resolver.levelAudio = &cfg.Audio
	}
	switch operation {
	case "fx":
		return fx.plans(ctx, c)
	case "feedback":
		return feedback.run(func(plans []PlanSpec) Result {
			return resolver.evaluateWith(ctx, plans, feedback.RenderSettings)
		})
	case "compare":
		return comparison.compare(ctx, resolver)
	case "search":
		return SearchLocal(c, q, cfg.Audio)
	case "plan":
		return Plan(c, req.Plans)
	case "refine", "shape":
		return refinement.variants(ctx, resolver, operation == "shape", shape.AutoNAM)
	default:
		if shared.EditID != "" {
			return (feedbackSource{EditID: &shared.EditID}).withBase(func(base PlanSpec, _ ToneSettings) Result {
				r := resolver.evaluateWith(ctx, []PlanSpec{base}, shared.RenderSettings)
				if r.Code == "ok" {
					r.PlanResult = &Result{Version: r.Version, Code: r.Code, Count: r.Count, Plans: r.Plans}
				}
				r.Plans = nil
				return r
			})
		}
		return resolver.evaluateWith(ctx, evaluation.Plans, evaluation.RenderSettings)
	}
}

var cancelled = errors.New("cancelled")

func catalog(ctx context.Context, kind string) (cfg config.Config, c *library.Catalog, err error) {
	if ctx.Err() != nil {
		return cfg, nil, cancelled
	}
	cfg, err = config.LoadResolved("")
	if err != nil {
		return cfg, nil, ConfigError
	}
	// ScanToneAssets skips symlink entries, but a parent of a scan root can redirect
	// the entire walk. Keep missing directories optional as in the library.
	for _, dir := range []string{cfg.ModelDir, cfg.IRDir, cfg.RigDir, cfg.PresetDir} {
		if dir == "" {
			continue
		}
		if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) && !dsp.DirectAssetPath(dir) {
			return cfg, nil, libraryError
		}
	}
	c, err = library.ScanToneAssets(ctx, cfg, kind)
	if ctx.Err() != nil {
		return cfg, nil, cancelled
	}
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || cfg.ModelDir == "" && cfg.IRDir == "" {
			return cfg, nil, NoMatch
		}
		return cfg, nil, libraryError
	}
	return cfg, c, nil
}
