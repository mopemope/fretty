package toneplan

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestRefineRounds(t *testing.T) {
	_, c, b := fixture(t)
	b.Bass = -2
	base := Plan(c, []PlanSpec{b}).Plans[0]
	r := Refine(c, Refinement{Base: &base, Field: "middle_db", Deltas: []int{1, 2}})
	if r.Count != 3 || !reflect.DeepEqual(r.Plans[0], base) || base.Steps != nil {
		t.Fatal(r)
	}
	original := config.Preset{InputDB: -7, OutputDB: -4}
	for i, s := range r.Plans {
		p, err := Resolve(c, s, original)
		if err != nil || p.Rig.Master != (dsp.Master{Bass: -2, Middle: i}) || p.InputDB != -7 || p.OutputDB != -4 || p.Rig.Blocks[0].SHA256 != b.Amp.SHA {
			t.Fatal(i, p, err)
		}
	}
	ms := Evaluate(c, r.Plans, false).Measurements
	if len(ms) != 3 || ms[0].Left == ms[1].Left || ms[1].Left == ms[2].Left {
		t.Fatal(ms)
	}
	selected := r.Plans[2]
	for _, edit := range []Adjustment{{"treble_db", -1}, {"amp_gain_db", 2}, {"bass_db", 1}} {
		r = Refine(c, Refinement{Base: &selected, Field: edit.Field, Deltas: []int{edit.Delta}})
		if r.Count != 2 || !reflect.DeepEqual(r.Plans[0], selected) {
			t.Fatal(r)
		}
		selected = r.Plans[1]
	}
	p, err := Resolve(c, selected, original)
	if err != nil || p.Rig.Master != (dsp.Master{Bass: -1, Middle: 2, Treble: -1}) || p.Rig.Blocks[0].InDB != 2 {
		t.Fatal(p, err)
	}
}

func TestRefineLimits(t *testing.T) {
	_, c, s := fixture(t)
	for _, req := range []Refinement{
		{Base: &s, Field: "output_db", Deltas: []int{1}},
		{Base: &s, Field: "middle_db", Deltas: []int{0}},
		{Base: &s, Field: "middle_db", Deltas: []int{4}},
		{Base: &s, Field: "middle_db", Deltas: []int{1, 1}},
		{Base: &s, Field: "middle_db", Deltas: []int{1, 2, 3}},
		{Base: &s, Field: "middle_db"},
		{Base: &s, Slot: new(1), Field: "middle_db", Deltas: []int{1}},
		{Field: "middle_db", Deltas: []int{1}},
	} {
		if r := Refine(c, req); r.Code != "invalid_request" || r.Count != 0 {
			t.Fatal(req, r)
		}
	}
	for _, tc := range []struct {
		edit func(*PlanSpec)
		code error
	}{
		{func(b *PlanSpec) { b.Reason = "do something" }, Invalid},
		{func(b *PlanSpec) { b.Amp.Role = "要確認" }, Unknown},
		{func(b *PlanSpec) { b.Cab = &Ref{} }, Double},
		{func(b *PlanSpec) { b.Amp.SHA = "" }, Changed},
		{func(b *PlanSpec) { b.Version = 2 }, Invalid},
		{func(b *PlanSpec) { b.Steps = []Adjustment{{"bass_db", 1}} }, Invalid},
		{func(b *PlanSpec) { b.Bass = 15 }, outOfRange},
		{func(b *PlanSpec) {
			b.Version = 2
			b.Gain = 12
			b.Steps = []Adjustment{{"amp_gain_db", 1}, {"amp_gain_db", -1}}
		}, outOfRange},
	} {
		b := s
		tc.edit(&b)
		if r := Refine(c, Refinement{Base: &b, Field: "bass_db", Deltas: []int{-1, 1}}); r.Code != tc.code.Error() || len(r.Plans) != 0 {
			t.Fatal(b, r)
		}
	}
	s.Version = 2
	for range MaxSteps {
		s.Steps = append(s.Steps, Adjustment{"middle_db", 1})
	}
	if _, err := Resolve(c, s, config.Preset{}); err != nil {
		t.Fatal(err)
	}
	if r := Refine(c, Refinement{Base: &s, Field: "bass_db", Deltas: []int{-1}}); r.Code != "invalid_request" {
		t.Fatal(r)
	}
}

func TestRefineReadOnly(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	_, c, s := fixture(t)
	req := Refinement{Batch: new("ABCDEFGHIJKLMNOPQRSTUVWXYZ"), Slot: new(1), Field: "middle_db", Deltas: []int{1}}
	if r := Refine(c, req); r.Code != "base_unavailable" {
		t.Fatal(r)
	}
	dir := filepath.Join(cache, "fretty-tone")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("created queue", err)
	}
	id, err := store([]PlanSpec{s})
	if err != nil {
		t.Fatal(err)
	}
	req.Batch = &id
	req.Slot = new(2)
	if r := Refine(c, req); r.Code != "base_unavailable" {
		t.Fatal(r)
	}
	req.Slot = new(1)
	path := filepath.Join(dir, id+".plan")
	old := time.Now().Add(-25 * time.Hour)
	if err := os.Chtimes(path, old, old); err != nil {
		t.Fatal(err)
	}
	if r := Refine(c, req); r.Code != "base_unavailable" {
		t.Fatal(r)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal("removed expired batch", err)
	}
}

func TestRefineHistoryIsolation(t *testing.T) {
	_, c, s := fixture(t)
	s.Version = 2
	s.Steps = []Adjustment{{"bass_db", -1}}
	r := Refine(c, Refinement{Base: &s, Field: "middle_db", Deltas: []int{1, 2}})
	if r.Count != 3 {
		t.Fatal(r)
	}
	r.Plans[0].Steps[0].Delta = 3
	if s.Steps[0].Delta != -1 || r.Plans[1].Steps[0].Delta != -1 || r.Plans[2].Steps[0].Delta != -1 {
		t.Fatal("shared refinement history")
	}
}

func TestRefineComparison(t *testing.T) {
	_, c, s := fixture(t)
	s.Version = 2
	s.Steps = []Adjustment{{"bass_db", -1}}
	for _, tc := range []struct {
		name string
		edit func([]PlanSpec) []PlanSpec
	}{
		{"missing control", func(p []PlanSpec) []PlanSpec { return p[1:] }},
		{"history", func(p []PlanSpec) []PlanSpec { p[2].Steps[0].Delta = -2; return p }},
		{"different field", func(p []PlanSpec) []PlanSpec { p[2].Steps[1].Field = "treble_db"; return p }},
		{"duplicate", func(p []PlanSpec) []PlanSpec { p[2] = p[1]; return p }},
		{"extra edit", func(p []PlanSpec) []PlanSpec { p[2].Steps = append(p[2].Steps, Adjustment{"bass_db", -1}); return p }},
		{"different asset", func(p []PlanSpec) []PlanSpec { p[2].Amp.ID = "another"; return p }},
		{"different IR", func(p []PlanSpec) []PlanSpec { p[2].Cab = &Ref{Role: "cab"}; return p }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := Refine(c, Refinement{Base: &s, Field: "middle_db", Deltas: []int{1, 2}})
			if r.Count != 3 || !validComparison(r.Plans) {
				t.Fatal(r)
			}
			if validComparison(tc.edit(r.Plans)) {
				t.Fatal("unrelated variant accepted")
			}
		})
	}
}
