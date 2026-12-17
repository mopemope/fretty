package toneplan

import (
	"context"
	"errors"
	"os"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

// Execute is the read-only JSON boundary shared by the CLI and stdio tools.
// Configuration always comes from the user's local settings.
func Execute(ctx context.Context, operation string, data []byte) Result {
	var q Query
	var refinement Refinement
	var req struct {
		Plans []PlanSpec `json:"plans"`
	}
	var evaluation struct {
		Version int        `json:"version"`
		Count   int        `json:"count"`
		Code    string     `json:"code"`
		Plans   []PlanSpec `json:"plans"`
	}
	switch operation {
	case "search":
		if Decode(data, &q) != nil {
			return Failure(Invalid)
		}
	case "plan":
		if Decode(data, &req) != nil {
			return Failure(Invalid)
		}
		for _, s := range req.Plans {
			if s.Version != 1 {
				return Failure(Invalid)
			}
		}
	case "refine":
		if Decode(data, &refinement) != nil {
			return Failure(Invalid)
		}
	case "evaluate":
		if Decode(data, &evaluation) != nil || evaluation.Version != 1 || evaluation.Code != "ok" || evaluation.Count != len(evaluation.Plans) {
			return Failure(Invalid)
		}
	default:
		return Failure(Invalid)
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	cfg, err := config.LoadResolved("")
	if err != nil {
		return Failure(ConfigError)
	}
	// ScanConfig skips symlink entries, but a parent of a scan root can redirect
	// the entire walk. Keep missing directories optional as in the library.
	for _, dir := range []string{cfg.ModelDir, cfg.IRDir, cfg.RigDir, cfg.PresetDir} {
		if dir == "" {
			continue
		}
		if _, err := os.Lstat(dir); !errors.Is(err, os.ErrNotExist) && !dsp.DirectAssetPath(dir) {
			return Failure(libraryError)
		}
	}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || cfg.ModelDir == "" && cfg.IRDir == "" {
			return Failure(NoMatch)
		}
		return Failure(libraryError)
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	switch operation {
	case "search":
		return SearchLocal(c, q, cfg.Audio)
	case "plan":
		return Plan(c, req.Plans)
	case "refine":
		return Refine(c, refinement)
	default:
		return evaluate(ctx, c, evaluation.Plans)
	}
}

var cancelled = errors.New("cancelled")
