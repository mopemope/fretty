package toneplan

import (
	"encoding/json/v2"
	"strings"
	"testing"
)

func TestAutoTrimProposals(t *testing.T) {
	dir, c, flat := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	check := func(r Result, want bool) {
		t.Helper()
		n := strings.Count(strings.Join(r.Hints, " "), "Auto NAM")
		if r.Code != "ok" || (n == 1) != want || n > 1 {
			t.Fatalf("want warning %v: %s %v", want, r.Code, r.Hints)
		}
	}
	flat.Version = 3
	manual := flat
	manual.Gain = -1
	moved := manual
	moved.Gain = 1
	check(Plan(c, []PlanSpec{flat, manual}), true)
	check(Plan(c, []PlanSpec{manual, moved}), false)
	check(Plan(c, []PlanSpec{flat, flat}), false)
	check(Plan(c, []PlanSpec{manual}), false)
	check(Plan(c, []PlanSpec{manual, moved, flat}), true)
	result := (matchRequest{Base: flat, Target: manual}).search(t.Context(), &Resolver{Catalog: c}, evaluationRiff(), diWindows{}, Result{Version: 1, Code: "ok"})
	if result.PlanResult == nil || result.Count != 2 || result.PlanResult.Plans[1].Gain == 0 {
		t.Fatal("expected a gain change", result.Code)
	}
	check(result, true)
	check(measurePlans(t, []PlanSpec{manual, flat}, nil), true)
	check(measurePlans(t, []PlanSpec{manual, moved}, nil), false)
	check(feedbackFromPlan(t, flat, "too_distorted"), true)
	check(feedbackFromPlan(t, flat, "harsh"), false)
	shaped, _ := json.Marshal(map[string]any{"base": manual, "goal": "more_drive"})
	check(Execute(t.Context(), "shape", shaped), true)
	r := Refine(c, Refinement{Base: &manual, Field: "amp_gain_db", Deltas: []int{1}})
	check(r, true)
	for _, op := range []string{"evaluate", "stage"} {
		send := func(hints []string) Result {
			req := r
			req.Hints = hints
			data, err := json.Marshal(req)
			if err != nil {
				t.Fatal(err)
			}
			return Execute(t.Context(), op, data)
		}
		check(send(r.Hints), true)
		check(send(nil), true)
		stale := Plan(c, []PlanSpec{flat})
		stale.Hints = r.Hints
		data, _ := json.Marshal(stale)
		if bad := Execute(t.Context(), op, data); bad.Code != "invalid_request" {
			t.Fatal("accepted stale hint", op)
		}
		if bad := send([]string{"untrusted warning"}); bad.Code != "invalid_request" {
			t.Fatal(bad.Code)
		}
	}
	id := selectFeedbackDI(t, steppedDI())
	if err := ChangeGuitar("set", Guitar{Name: "My guitar", Output: "high"}); err != nil {
		t.Fatal(err)
	}
	selected := ExecuteGuitar(t.Context(), []byte("{}"), false)
	args := map[string]any{"guitar_id": selected.Guitar.ID, "base": flat}
	for _, di := range []bool{false, true} {
		if di {
			args["selection_id"] = id
		}
		raw, _ := json.Marshal(map[string]any{"suggest": args})
		suggestion := ExecuteGuitar(t.Context(), raw, di)
		check(suggestion, true)
		if suggestion.GuitarChange == nil || suggestion.GuitarChange.Delta != -1 || suggestion.PlanResult == nil || len(suggestion.PlanResult.Hints) != 0 {
			t.Fatal(suggestion)
		}
	}
}
