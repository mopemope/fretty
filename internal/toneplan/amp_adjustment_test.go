package toneplan

import (
	"encoding/json/v2"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestRefineAmpRoundTrip(t *testing.T) {
	dir, c, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	// Start with a named sound and a prior edit. Only the edited children
	// should switch to custom controls, preserving the existing Gate and EQ.
	named := comparison(base, "metal")[0]
	first := Refine(c, Refinement{Base: &named, Field: "bass_db", Deltas: []int{1}})
	if first.Count != 2 {
		t.Fatal(first.Code)
	}
	selected := first.Plans[1]
	original, err := selected.controls()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		field string
		value AmpControls
	}{
		{"gain_db", AmpControls{GainDB: 2}}, {"presence_db", AmpControls{Presence: 2}}, {"resonance_db", AmpControls{Resonance: 2}},
	} {
		q := Refinement{Base: &selected, Field: tc.field, Deltas: []int{-1, 2}, Locked: Locks{"amp_gain_db", "drive"}}
		raw, _ := json.Marshal(q)
		r := Execute(t.Context(), "refine", raw)
		if r.Count != 3 || !reflect.DeepEqual(r.Plans[0], selected) || !validComparison(r.Plans) {
			t.Fatal(tc, r.Code)
		}
		b := r.Plans[2]
		want := original
		want.Controls = tc.value
		if v, err := b.controls(); err != nil || v != want || b.Version != 5 || b.Style != "" || len(b.Steps) != 2 || b.Steps[1] != (Adjustment{tc.field, 2}) {
			t.Fatal(tc, b, v, err)
		}
		data, _ := json.Marshal(r)
		ev := Execute(t.Context(), "evaluate", data)
		if ev.Count != 3 || *ev.Measurements[2].Settings != want {
			t.Fatal(tc, ev.Code)
		}
		ev.Stage()
		if ev.Batch == "" || ev.Measurements[2].Slot == 0 {
			t.Fatal(tc, ev.Code)
		}
		back := Refine(c, Refinement{Batch: &ev.Batch, Slot: &ev.Measurements[2].Slot, Field: tc.field, Deltas: []int{-2}})
		if back.Count != 2 || !validComparison(back.Plans) || back.Plans[1].Version != 3 || back.Plans[1].Controls != nil {
			t.Fatal(tc, back)
		}
		if v, err := back.Plans[1].controls(); err != nil || v != original {
			t.Fatal(v, err)
		}
		r.Plans[1].Controls.Presence++
		if validComparison(r.Plans) || *r.Plans[2].Controls != tc.value || selected.Controls != nil {
			t.Fatal("aliased or unchecked amp edit")
		}
		q.Locked = Locks{tc.field}
		if got := Refine(c, q); got.Code != "locked_control" {
			t.Fatal(tc, got.Code)
		}
	}
}

func TestRefineAmpLimits(t *testing.T) {
	_, c, base := fixture(t)
	fx := &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 380, Mix: .18}}}
	base.Version, base.FX = 4, fx
	up := Refine(c, Refinement{Base: &base, Field: "gain_db", Deltas: []int{1}})
	if up.Count != 2 || up.Plans[1].Version != 5 || up.Plans[1].effects() != *fx {
		t.Fatal(up.Code)
	}
	down := Refine(c, Refinement{Base: &up.Plans[1], Field: "gain_db", Deltas: []int{-1}})
	if down.Count != 2 || down.Plans[1].Version != 4 || down.Plans[1].effects() != *fx || !validComparison(down.Plans) {
		t.Fatal(down)
	}
	base.Version, base.Controls = 5, &AmpControls{GainDB: 11, Presence: -5, Resonance: 5, LevelTrim: true}
	for _, step := range []Adjustment{{"gain_db", 1}, {"presence_db", -1}, {"resonance_db", 1}} {
		q := Refinement{Base: &base, Field: step.Field, Deltas: []int{step.Delta, 2 * step.Delta}}
		if r := Refine(c, q); r.Code != outOfRange.Error() || r.Count != 0 {
			t.Fatal(step, r.Code)
		}
		q.Deltas = q.Deltas[:1]
		r := Refine(c, q)
		if r.Count != 2 || !r.Plans[1].Controls.LevelTrim || !validComparison(r.Plans) {
			t.Fatal(step, r.Code)
		}
		r.Plans[1].Steps[0].Delta = -step.Delta
		if _, _, _, _, err := r.Plans[1].Settings(); err == nil {
			t.Fatal("out-of-range earlier controls", step)
		}
	}
}

func TestFeedbackAmp(t *testing.T) {
	_, base := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	id := selectFeedbackDI(t, steppedDI())
	call := func(base PlanSpec, selection string, locks []string, issues ...string) Result {
		req := map[string]any{"base": base, "issues": issues, "auto_nam": true, "locked": locks}
		if selection != "" {
			req["selection_id"] = selection
		}
		raw, _ := json.Marshal(req)
		return ExecuteDI(t.Context(), "feedback", raw)
	}
	issues := []string{"too_little_amp_gain", "too_much_presence", "too_little_resonance"}
	for _, selection := range []string{"", id} {
		r := call(base, selection, []string{"amp_gain_db", "drive"}, issues...)
		if r.Code != "ok" || r.Count != 3 || len(r.Feedback) != 3 || r.PlanResult == nil || !r.EffectiveRender.PerPlanAmp {
			t.Fatal(r.Code, r.Hints)
		}
		for i, name := range []string{"gain_db", "presence_db", "resonance_db"} {
			sign := float32(1)
			if i == 1 {
				sign = -1
			}
			if change := r.Feedback[i]; change.Control != name || !slices.Equal(change.After, []float32{sign, 2 * sign}) {
				t.Fatal(change)
			}
			if x := call(base, selection, []string{name}, issues...); x.Code != "locked_control" || x.PlanResult != nil {
				t.Fatal(name, x.Code)
			}
		}
		for i, m := range r.Measurements {
			want := AmpControls{GainDB: i, Presence: -i, Resonance: i}
			if m.Settings.Gain != 0 || m.Settings.Controls != want || *m.NAMInputGainDB != float64(-4+i) || r.PlanResult.Plans[i].ampControls() != want {
				t.Fatal(i, m.Settings)
			}
		}
		back := call(r.PlanResult.Plans[2], selection, []string{"amp_gain_db"}, "too_much_amp_gain", "too_little_presence", "too_much_resonance")
		if back.Count != 3 || back.PlanResult.Plans[2].Version != 3 || back.PlanResult.Plans[2].Controls != nil {
			t.Fatal(back.Code)
		}
	}
	// Temporary overrides would mask the newly saved controls, even for
	// a legacy base with no active knobs.
	for key, value := range map[string]any{"amp_knob_db": 0, "amp_level_trim": false} {
		args := map[string]any{"base": base, "issues": []string{"too_much_presence"}, key: value}
		raw, _ := json.Marshal(args)
		if x := Execute(t.Context(), "feedback", raw); x.Code != "invalid_request" || x.PlanResult != nil {
			t.Fatal(key, x.Code)
		}
	}
	// Combining IN and GAIN must account for both shifts and the removed trim.
	r := call(base, "", []string{}, "too_distorted", "too_much_amp_gain")
	if r.Code != "gain_direction_conflict" || r.PlanResult != nil {
		t.Fatal(r.Code)
	}
	for _, bad := range [][]string{{"too_much_amp_gain", "too_little_amp_gain"}, {"too_much_presence", "too_little_presence"}, {"too_clean", "too_much_amp_gain"}} {
		if x := call(base, "", []string{}, bad...); x.Code != "invalid_request" {
			t.Fatal(bad, x.Code)
		}
	}
	if x := call(base, "", []string{"gain_db"}, "too_clean"); x.Count != 3 {
		t.Fatal(x.Code)
	}
	base.Version, base.Controls = 5, &AmpControls{LevelTrim: true, GainDB: 11}
	r = call(base, "", []string{}, "too_little_amp_gain")
	if r.Count != 2 || !r.Measurements[1].Settings.Controls.LevelTrim || r.Measurements[1].Settings.Controls.GainDB != 12 {
		t.Fatal(r.Code)
	}
}

func TestFeedbackAmpSharedConflict(t *testing.T) {
	_, base := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	original := dsp.Edit{Gate: dsp.DefaultGate()}
	edit := original
	edit.Blocks[0].AmpTone.Presence = 2
	id, err := ShareEdit(base, original, edit)
	if err != nil {
		t.Fatal(err)
	}
	run := func(op string, args map[string]any) Result {
		raw, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		return Execute(t.Context(), op, raw)
	}
	r := run("feedback", map[string]any{"edit_id": id, "auto_nam": true, "issues": []string{"too_distorted"}})
	if r.Code != "gain_direction_conflict" || r.PlanResult != nil || !strings.Contains(strings.Join(r.Hints, " "), "plan_result.plans[0]") {
		t.Fatal(r.Code, r.Hints)
	}
	shared := run("evaluate", map[string]any{"edit_id": id})
	if shared.PlanResult == nil || shared.PlanResult.Count != 1 {
		t.Fatal(shared.Code)
	}
	retry := run("refine", map[string]any{"base": shared.PlanResult.Plans[0], "field": "gain_db", "deltas_db": []int{-1}, "locked": []string{"amp_gain_db"}})
	if retry.Count != 2 || retry.Plans[1].ampControls() != (AmpControls{GainDB: -1, Presence: 2}) || retry.Plans[1].Gain != 0 {
		t.Fatal(retry)
	}
}
