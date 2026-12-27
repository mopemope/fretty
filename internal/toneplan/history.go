package toneplan

import (
	"context"
	"slices"
)

type pick struct {
	Base  *PlanSpec `json:"base"`
	Batch *string   `json:"batch"`
	Slot  *int      `json:"stage_slot"`
}

func (p pick) valid() bool {
	if p.Base != nil {
		return p.Batch == nil && p.Slot == nil
	}
	return p.Batch != nil && batchName.MatchString(*p.Batch+".plan") && p.Slot != nil && *p.Slot >= 1 && *p.Slot <= 3
}

// Read once per request, only for staged picks. Queue maintenance and asset
// loading stay outside selection. Never construct a path from a supplied ID.
type proposalSnapshot []Batch

func (q *proposalSnapshot) selectPlan(p pick) (PlanSpec, error) {
	if !p.valid() {
		return PlanSpec{}, Invalid
	}
	if p.Base != nil {
		return *p.Base, nil
	}
	if *q == nil {
		batches, err := readBatches(false)
		if err != nil {
			return PlanSpec{}, baseUnavailable
		}
		*q = batches
	}
	for _, b := range *q {
		if b.ID == *p.Batch && *p.Slot <= len(b.Plans) {
			return b.Plans[*p.Slot-1], nil
		}
	}
	return PlanSpec{}, baseUnavailable
}

type HistoryBatch struct {
	Batch string        `json:"batch"`
	Slots []HistorySlot `json:"slots"`
}

type HistorySlot struct {
	Slot       int          `json:"stage_slot"`
	AssetGroup int          `json:"asset_group"`
	Settings   ToneSettings `json:"settings"`
	Style      string       `json:"style,omitempty"`
	Variant    string       `json:"variant,omitempty"`
	LastStep   *Adjustment  `json:"last_step,omitempty"`
}

// Only expose validated controls and response-local group numbers. Even a
// hand-edited cache file must not supply names, paths or arbitrary prose.
func history(ctx context.Context, data []byte) Result {
	var req struct {
		Limit *int `json:"limit"`
	}
	if Decode(data, &req) != nil {
		return InvalidRequest("history")
	}
	limit := DefaultHistoryLimit
	if req.Limit != nil {
		limit = *req.Limit
	}
	if limit < 1 || limit > MaxHistoryLimit {
		return InvalidRequest("history")
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	batches, err := listBatches(false)
	if err != nil {
		return Result{Version: 1, Code: "history_unavailable", Hints: []string{"Check the private proposal cache or retry after staging finishes."}}
	}
	r := Result{Version: 1, Code: "ok", Count: min(limit, len(batches))}
	if r.Count == 0 {
		r.Hints = []string{"No recent staged proposals. Use a previous plan as base or start with tone_guide."}
	}
	var groups []PlanSpec
	for _, b := range batches[:r.Count] {
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		row := HistoryBatch{Batch: b.ID}
		for i, p := range b.Plans {
			settings, err := p.controls()
			if err != nil {
				return Failure(err)
			}
			group := slices.IndexFunc(groups, p.sameAssets)
			if group == -1 {
				group = len(groups)
				groups = append(groups, p)
			}
			// Retain only room controls, never the IR identifiers.
			settings.FX.Room.ID, settings.FX.Room.SHA = "", ""
			slot := HistorySlot{Slot: i + 1, AssetGroup: group + 1, Settings: settings, Style: p.Style, Variant: p.Variant}
			if n := len(p.Steps); n > 0 {
				slot.LastStep = &p.Steps[n-1]
			}
			row.Slots = append(row.Slots, slot)
		}
		r.History = append(r.History, row)
	}
	return r
}

const (
	DefaultHistoryLimit = 3
	MaxHistoryLimit     = maxBatches
)
