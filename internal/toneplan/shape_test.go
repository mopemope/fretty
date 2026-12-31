package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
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
		r := q.variants(t.Context(), &Resolver{Catalog: c}, true, false)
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

func TestShapeDirection(t *testing.T) {
	for _, tc := range []struct {
		ref, goal       string
		in, count, kept int
	}{
		{"4", "cleaner", 0, 0, 0}, {"-4", "more_drive", 0, 0, 0},
		{"1", "cleaner", 0, 2, 2}, {"-1", "more_drive", 0, 2, 2},
		{"4", "more_drive", -1, 2, 2}, {"-4", "cleaner", 1, 2, 2},
		{"4", "more_drive", 0, 3, 1}, {"4", "warmer", 0, 3, 1}, {"", "cleaner", 0, 3, 1},
	} {
		_, base := calibratedPlan(t, tc.ref)
		setDeviceReference(t, "0")
		base.Version, base.Gain, base.Controls = 5, tc.in, &AmpControls{GainDB: 3, LevelTrim: true}
		shape := func(auto bool) Result {
			raw, _ := json.Marshal(map[string]any{"base": base, "goal": tc.goal, "auto_nam": auto})
			return Execute(t.Context(), "shape", raw)
		}
		original := shape(false)
		if original.Count != 3 {
			t.Fatal(tc, original.Code)
		}
		filtered := shape(true)
		if tc.count == 0 {
			if filtered.Code != "gain_direction_conflict" || filtered.Count != 0 || len(filtered.Plans) != 0 || filtered.PlanResult != nil {
				t.Fatal(tc, filtered.Code, filtered.Count)
			}
		} else {
			if filtered.Code != "ok" || filtered.Count != tc.count || !validComparison(filtered.Plans) || filtered.Plans[1].Steps[0].Delta != tc.kept {
				t.Fatal(tc, filtered)
			}
			data, _ := json.Marshal(filtered)
			if got := Execute(t.Context(), "evaluate", data); got.Code != "ok" || got.Count != tc.count {
				t.Fatal(tc, got.Code)
			}
		}
		if tc.count == 3 {
			continue
		}
		// The user may enable Auto NAM only after receiving a shape.
		raw, _ := json.Marshal(map[string]any{"plans": original.Plans, "mode": "settings", "selection_id": selectFeedbackDI(t, steppedDI()), "auto_nam": true})
		for _, r := range []Result{
			measurePlans(t, original.Plans, map[string]any{"auto_nam": true}),
			ExecuteDI(t.Context(), "di_evaluate", raw),
		} {
			if r.Code != filtered.Code || r.Count != tc.count || len(r.Measurements) != tc.count || r.Batch != "" {
				t.Fatal(tc, r.Code, r.Count)
			}
			if tc.count == 0 {
				if r.PlanResult != nil || len(r.Plans) > 0 {
					t.Fatal("unsafe forwarding")
				}
			} else if r.PlanResult == nil || !reflect.DeepEqual(r.PlanResult.Plans, filtered.Plans) || r.Measurements[1].Relative.Reference != 1 || gainConflict(r.Measurements[0], r.Measurements[1]) {
				t.Fatal(tc, r.PlanResult)
			}
		}
	}
}

func TestShapeFractionalReference(t *testing.T) {
	for _, tc := range []struct{ device, model, goal string }{
		{"3.1", "4.1", "cleaner"}, {"4.1", "3.1", "more_drive"},
	} {
		_, base := calibratedPlan(t, tc.model)
		setDeviceReference(t, tc.device)
		raw, _ := json.Marshal(map[string]any{"base": base, "amounts_db": []int{1}, "goal": tc.goal, "auto_nam": true})
		if r := Execute(t.Context(), "shape", raw); r.Code != "gain_direction_conflict" {
			t.Error(tc, r.Code)
		}
	}
}

func TestShapeFilteredFailure(t *testing.T) {
	r := Result{Version: 1, Code: "ok", Count: 2, Measurements: []Measurement{{Code: "ok"}, {Code: "clipped"}}}
	r.narrowedShape([]PlanSpec{{}, {}})
	if r.Code != "comparison_unavailable" || r.PlanResult != nil {
		t.Fatal("offered a clipped comparison for staging")
	}
}
