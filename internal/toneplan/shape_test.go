package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestShapeRounds(t *testing.T) {
	dir, c, s := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	start := comparison(s, "metal")[0]
	first := Refine(c, Refinement{Base: &start, Field: "gate_threshold_db", Deltas: []int{-2}})
	if first.Code != "ok" {
		t.Fatal(first)
	}
	base := first.Plans[1]
	data, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	r := Execute(t.Context(), "shape", fmt.Appendf(nil, `{"base":%s,"goal":"tighter"}`, data))
	if r.Code != "ok" || r.Count != 3 || !reflect.DeepEqual(r.Plans[0], base) || LatestBatchID() != "" {
		t.Fatal(r)
	}
	for i, p := range r.Plans {
		m, gain, gate, _, err := p.Settings()
		if err != nil || m != (dsp.Master{Bass: -2 - i, Middle: -1 + i, Treble: 1}) || gain != 3 ||
			!gate.Enabled || gate.Threshold != -50 || p.Amp != s.Amp || p.Variant != "Tight" || p.Steps[0] != base.Steps[0] {
			t.Fatal(p, m, gain, gate, err)
		}
	}
	input, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	e := Execute(t.Context(), "evaluate", input)
	if e.Code != "ok" || len(e.Measurements) != 3 || e.Measurements[0].Left == e.Measurements[1].Left || e.Measurements[1].Left == e.Measurements[2].Left {
		t.Fatal(e)
	}
	for i, m := range e.Measurements[1:] {
		d := m.Relative
		if d == nil || d.Reference != 1 || d.Low == nil || d.Mid == nil || d.High == nil || *d.Low >= 0 || *d.Mid <= 0 {
			t.Fatal("expected less bass and more mids after RMS matching", d)
		}
		t.Logf("tighter %d dB: RMS %+.3f dB, low/mid/high balance %+.3f/%+.3f/%+.3f dB", i+1, d.RMS, *d.Low, *d.Mid, *d.High)
	}
	e.Stage()
	next := Execute(t.Context(), "shape", fmt.Appendf(nil, `{"batch":%q,"stage_slot":3,"goal":"warmer","amounts_db":[3]}`, e.Batch))
	if e.Batch == "" || next.Count != 2 || !reflect.DeepEqual(next.Plans[0], r.Plans[2]) || LatestBatchID() != e.Batch {
		t.Fatal(next)
	}
	last := Refine(c, Refinement{Base: &next.Plans[1], Field: "amp_gain_db", Deltas: []int{-1}})
	if last.Count != 2 || !validComparison(last.Plans) {
		t.Fatal(last)
	}
	m, gain, _, _, err := last.Plans[1].Settings()
	if err != nil || m != (dsp.Master{Bass: -4, Middle: 4, Treble: -2}) || gain != 2 {
		t.Fatal(m, gain, err)
	}
	// Both goals are valid individually. Mixing them would no longer compare
	// independent strengths of one edit against the chosen control.
	r.Plans[2].Steps[1].Field = "brighter"
	r.Plans[2].Reason = ""
	if bad := Evaluate(c, r.Plans, true); bad.Code != "invalid_request" || bad.Batch != "" || LatestBatchID() != e.Batch {
		t.Fatal(bad)
	}
}

func TestShapeGoals(t *testing.T) {
	_, c, base := fixture(t)
	want := map[string]ToneSettings{
		"tighter":    {Bass: -2, Middle: 2},
		"warmer":     {Middle: 2, Treble: -2},
		"brighter":   {Bass: -2, Treble: 2},
		"fuller":     {Bass: 2, Middle: 2},
		"cleaner":    {Gain: -2, Treble: 2},
		"more_drive": {Gain: 2, Bass: -2},
	}
	if len(ShapeGoals()) != len(want) {
		t.Fatal(ShapeGoals())
	}
	for _, goal := range ShapeGoals() {
		q, err := (shapeRequest{Base: &base, Goal: goal, Amounts: []int{2}}).refinement()
		if err != nil {
			t.Fatal(err)
		}
		r := q.variants(t.Context(), c, true)
		if r.Count != 2 || !validComparison(r.Plans) || r.Plans[1].ShapeLabel() == "" {
			t.Fatal(goal, r)
		}
		m, g, gate, _, err := r.Plans[1].Settings()
		got := ToneSettings{Gain: g, Bass: m.Bass, Middle: m.Middle, Treble: m.Treble}
		if err != nil || gate.Enabled || got != want[goal] {
			t.Fatal(goal, got, err)
		}
	}
}

func TestShapeLimits(t *testing.T) {
	dir, _, s := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	call := func(op string, base PlanSpec, args string) Result {
		t.Helper()
		data, err := json.Marshal(base)
		if err != nil {
			t.Fatal(err)
		}
		return Execute(t.Context(), op, fmt.Appendf(nil, `{"base":%s,%s}`, data, args))
	}
	for _, args := range []string{
		`"goal":"bass_db"`, `"goal":"unknown"`, `"goal":"warmer","stage_slot":1`,
		`"goal":"warmer","batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","stage_slot":1`,
		`"goal":"warmer","amounts_db":[]`, `"goal":"warmer","amounts_db":[1,1]`,
		`"goal":"warmer","amounts_db":[-1]`, `"goal":"warmer","amounts_db":[0]`,
		`"goal":"warmer","amounts_db":[4]`, `"goal":"warmer","amounts_db":[1,2,3]`,
		`"goal":"warmer","amounts_db":null`, `"goal":"warmer","field":"bass_db"`,
	} {
		if r := call("shape", s, args); r.Code != "invalid_request" || r.Count != 0 {
			t.Fatal(args, r)
		}
	}
	if r := call("refine", s, `"field":"warmer","deltas_db":[1]`); r.Code != "invalid_request" {
		t.Fatal(r)
	}
	s.Gain = 11
	if r := call("shape", s, `"goal":"more_drive"`); r.Code != "adjustment_out_of_range" || len(r.Plans) != 0 || len(r.Hints) == 0 {
		t.Fatal(r)
	}
	s.Version = 2
	s.Steps = []Adjustment{{"warmer", -1}}
	if _, _, _, _, err := s.Settings(); err != Invalid {
		t.Fatal("accepted a negative shape amount")
	}
	s.Steps = nil
	for range MaxSteps {
		s.Steps = append(s.Steps, Adjustment{"warmer", 1})
	}
	if r := call("shape", s, `"goal":"tighter"`); r.Code != "invalid_request" || len(r.Plans) != 0 {
		t.Fatal(r)
	}
}
