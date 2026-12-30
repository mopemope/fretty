package toneplan

import (
	"fmt"
	"maps"
	"slices"
)

// A goal is one atomic history step. Keep its meaning stable across the
// planner, offline evaluation and later batch loading. Gate never changes.
type shape struct{ gain, bass, middle, treble int }

var shapes = map[string]shape{
	"tighter":    {bass: -1, middle: 1},
	"warmer":     {middle: 1, treble: -1},
	"brighter":   {bass: -1, treble: 1},
	"fuller":     {bass: 1, middle: 1},
	"cleaner":    {gain: -1, treble: 1},
	"more_drive": {gain: 1, bass: -1},
}

func ShapeGoals() []string { return slices.Sorted(maps.Keys(shapes)) }

type shapeRequest struct {
	AutoNAM bool      `json:"auto_nam,omitempty"`
	Locked  Locks     `json:"locked,omitempty"`
	Base    *PlanSpec `json:"base"`
	Batch   *string   `json:"batch"`
	Slot    *int      `json:"stage_slot"`
	Goal    string    `json:"goal"`
	Amounts []int     `json:"amounts_db"`
}

func (q shapeRequest) refinement() (Refinement, error) {
	if _, ok := shapes[q.Goal]; !ok {
		return Refinement{}, Invalid
	}
	if q.Amounts == nil {
		q.Amounts = []int{1, 2}
	}
	for _, d := range q.Amounts {
		if d < 1 || d > 3 {
			return Refinement{}, Invalid
		}
	}
	return Refinement{Locked: q.Locked, Base: q.Base, Batch: q.Batch, Slot: q.Slot, Field: q.Goal, Deltas: q.Amounts}, nil
}

// ShapeLabel describes the last coordinated edit, if any. Never echo an
// arbitrary field name from a proposal.
func (s PlanSpec) ShapeLabel() string {
	if n := len(s.Steps); n > 0 {
		step := s.Steps[n-1]
		if _, ok := shapes[step.Field]; ok {
			return fmt.Sprintf("%s %d dB", step.Field, step.Delta)
		}
	}
	return ""
}
