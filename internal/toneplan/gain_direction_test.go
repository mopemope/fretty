package toneplan

import (
	"encoding/json/v2"
	"strings"
	"testing"
)

func TestGainDirectionSuggestions(t *testing.T) {
	for _, tc := range []struct{ output, reference, issue string }{{"high", "4", "too_distorted"}, {"low", "-4", "too_clean"}} {
		t.Run(tc.output, func(t *testing.T) {
			_, base := calibratedPlan(t, tc.reference)
			setDeviceReference(t, "0")
			if err := ChangeGuitar("set", Guitar{Name: "test", Output: tc.output}); err != nil {
				t.Fatal(err)
			}
			selected := ExecuteGuitar(t.Context(), []byte("{}"), false)
			if selected.Guitar == nil {
				t.Fatal(selected.Code)
			}
			for _, id := range []string{"", selectFeedbackDI(t, steppedDI())} {
				args := map[string]any{"base": base, "auto_nam": true, "amp_knob_db": -2, "amp_level_trim": true}
				if id != "" {
					args["selection_id"] = id
				}
				args["guitar_id"] = selected.Guitar.ID
				raw, _ := json.Marshal(map[string]any{"suggest": args})
				g := ExecuteGuitar(t.Context(), raw, id != "")
				if g.Code != "no_guitar_suggestion" || g.GuitarChange != nil || g.PlanResult != nil || !strings.Contains(strings.Join(g.Hints, " "), "amp_knob_db") {
					t.Errorf("guitar: %s %v", g.Code, g.Hints)
				}
				delete(args, "guitar_id")
				args["issues"] = []string{tc.issue}
				raw, _ = json.Marshal(args)
				f := ExecuteDI(t.Context(), "feedback", raw)
				if f.Code != "gain_direction_conflict" || f.PlanResult != nil || len(f.Feedback) > 0 || (f.DI != nil) != (id != "") || f.Count != 1 || len(f.Measurements) != 1 {
					t.Errorf("feedback: %s %v count %d", f.Code, f.Hints, f.Count)
				}
			}
		})
	}
}

func TestGainDirectionPartial(t *testing.T) {
	for _, tc := range []struct {
		reference   string
		start, want int
	}{
		{"1", 0, -2},   // First step cancels the correction exactly.
		{"1.5", 0, -2}, // First step reverses it.
		{"-4", 1, -1},  // Returning to zero would increase effective gain.
		{"-4", 2, 1},   // Only the second step reaches zero.
	} {
		_, base := calibratedPlan(t, tc.reference)
		setDeviceReference(t, "0")
		base.Gain = tc.start
		raw, _ := json.Marshal(map[string]any{"base": base, "issues": []string{"too_distorted", "harsh"}, "auto_nam": true})
		r := Execute(t.Context(), "feedback", raw)
		if r.Code != "ok" || r.Count != 2 || len(r.Measurements) != 2 || r.PlanResult == nil || len(r.PlanResult.Plans) != 2 || len(r.Feedback) != 2 {
			t.Fatal(tc, r.Code, r.Count, r.Hints)
		}
		p := r.PlanResult.Plans[1]
		if p.Gain != tc.want || p.Treble != tc.want-tc.start || r.Measurements[1].Settings.Gain != p.Gain || r.Measurements[1].Relative.Reference != 1 {
			t.Fatal(tc, p)
		}
		for i, want := range []int{p.Gain, p.Treble} {
			if after := r.Feedback[i].After; len(after) != 1 || after[0] != float32(want) {
				t.Fatal(tc, r.Feedback)
			}
		}
	}
}

func TestGainDirectionGuide(t *testing.T) {
	for _, tc := range []struct {
		reference string
		named     bool
		count     int
	}{{"4", false, 1}, {"3", false, 2}, {"3", true, 2}, {"4", true, 1}} {
		_, base := calibratedPlan(t, tc.reference)
		setDeviceReference(t, "0")
		q := map[string]any{"amp": base.Amp, "auto_nam": true}
		if tc.named {
			q["style"] = "clean"
		} else {
			q["target"] = Target{Style: "clean", Gain: "clean"}
		}
		raw, _ := json.Marshal(q)
		r := Execute(t.Context(), "guide", raw)
		if r.Count != tc.count || len(r.Measurements) != r.Count || strings.Contains(strings.Join(r.Hints, " "), "amp_knob_db") != (tc.count == 1) {
			t.Fatal(tc, r.Code, r.Count, r.Hints)
		}
		if tc.count == 1 {
			if r.Code != "gain_direction_conflict" || r.PlanResult != nil || r.Batch != "" {
				t.Fatal(r.Code)
			}
			continue
		}
		if r.Code != "ok" || r.PlanResult == nil || r.PlanResult.Plans[0].Gain != 0 || r.PlanResult.Plans[1].Gain != -4 || r.Measurements[1].Relative.Reference != 1 {
			t.Fatal(tc, r.Code)
		}
		again := measurePlans(t, r.PlanResult.Plans, map[string]any{"auto_nam": true})
		if again.Code != "ok" || again.Measurements[1].Relative.Reference != 1 || again.Measurements[1].TruePeak != r.Measurements[1].TruePeak {
			t.Fatal(tc, again.Code)
		}
	}
}

func TestGainDirectionScope(t *testing.T) {
	_, base := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	manual := base
	manual.Gain = -1
	r := measurePlans(t, []PlanSpec{base, manual}, map[string]any{"auto_nam": true, "amp_knob_db": 4, "amp_level_trim": true})
	if r.Code != "ok" || len(r.Measurements) != 2 {
		t.Fatal(r.Code)
	}
	for i, want := range []float64{0, 3} {
		m := r.Measurements[i]
		if m.NAMInputGainDB == nil || *m.NAMInputGainDB != want {
			t.Fatal(i, m)
		}
	}
	for _, tc := range []struct {
		issue  string
		auto   bool
		locked bool
		code   string
	}{
		{"too_clean", true, false, "ok"}, {"too_distorted", false, false, "ok"}, {"harsh", true, false, "ok"}, {"too_distorted", true, true, "locked_control"},
	} {
		args := map[string]any{"base": base, "auto_nam": tc.auto, "issues": []string{tc.issue}}
		if tc.locked {
			args["locked"] = []string{"amp_gain_db"}
		}
		raw, _ := json.Marshal(args)
		r := Execute(t.Context(), "feedback", raw)
		if r.Code != tc.code || r.Code == "ok" && (r.Count != 3 || r.PlanResult == nil || (r.Measurements[0].NAMInputGainDB != nil) != tc.auto) {
			t.Fatal(tc, r.Code, r.Hints)
		}
	}
}

func TestGainDirectionRejectedSibling(t *testing.T) {
	q := feedbackRequest{Issues: []string{"too_distorted"}}
	for _, code := range []string{"ok", "clipped", "silent"} {
		r := q.compare(PlanSpec{}, ToneSettings{}, func(plans []PlanSpec) Result {
			rows := []Measurement{
				{Code: "ok", Settings: &ToneSettings{}, RenderDetails: RenderDetails{NAMInputGainDB: new(-1.5)}},
				{Code: code, Settings: &ToneSettings{Gain: -1}, RenderDetails: RenderDetails{NAMInputGainDB: new(-1.0)}},
				{Code: "ok", Settings: &ToneSettings{Gain: -2}, RenderDetails: RenderDetails{NAMInputGainDB: new(-2.0)}},
			}
			if code == "ok" {
				rows[2].IdenticalTo = 2
			}
			result := Result{Version: 1, Code: "ok", Plans: plans, Count: 3, Measurements: rows}
			result.warnMeasurements(0)
			return result
		})
		if r.Code != "ok" || r.Count != 2 || r.Measurements[1].IdenticalTo != 0 || r.PlanResult.Plans[1].Gain != -2 || strings.Contains(strings.Join(r.Hints, " "), "Exclude") {
			t.Errorf("%s: %s %d %v", code, r.Code, r.Count, r.Hints)
		}
	}
}
