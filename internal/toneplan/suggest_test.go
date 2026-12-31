package toneplan

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

func profileVote(t *testing.T, v library.ToneVote) {
	t.Helper()
	if _, err := library.SaveToneVote(v); err != nil {
		t.Fatal(err)
	}
}

func TestProfileSuggestion(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	base.Version, base.Gain, base.Middle, base.GateDB = 4, -3, 1, -55
	base.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 230, Mix: .12}}}
	base.Steps = []Adjustment{{"treble_db", 1}}
	ask := func(locked Locks, target *Target) Result {
		t.Helper()
		s := map[string]any{"base": base}
		if locked != nil {
			s["locked"] = locked
		}
		if target != nil {
			s["target"] = target
		}
		raw, _ := json.Marshal(map[string]any{"suggest": s})
		if x := ProfileResult(raw); x.Code != "invalid_request" {
			t.Fatal("CLI accepted suggestion")
		}
		return ExecuteProfile(t.Context(), raw, false)
	}
	for range 2 {
		profileVote(t, library.ToneVote{-1, 1, 1, 1})
	}
	if r := ask(nil, nil); r.Code != "no_profile_suggestion" || r.PlanResult != nil || r.Profile == nil {
		t.Fatal(r)
	}
	for range 2 {
		profileVote(t, library.ToneVote{-1, -1, 1, 1})
	}
	profileVote(t, library.ToneVote{0, 0, 1, 1})
	r := ask(nil, nil)
	if r.Code != "ok" || r.Profile == nil || r.Profile.Count != 5 || r.ProfileChange == nil || r.ProfileChange.Field != "treble_db" || r.ProfileChange.Delta != 1 || r.Count != 2 || len(r.Measurements) != 2 || r.PlanResult == nil || len(r.PlanResult.Plans) != 2 || LatestBatchID() != "" {
		t.Fatal(r)
	}
	for i, p := range r.PlanResult.Plans {
		if p.Treble != 1+i || p.Middle != 1 || p.Bass != 0 || p.Gain != base.Gain || p.GateDB != base.GateDB || p.effects() != base.effects() || !p.sameAssets(base) || len(p.Steps) != 0 {
			t.Fatal(p)
		}
	}
	data, _ := json.Marshal(r.PlanResult)
	if x := Execute(t.Context(), "evaluate", data); strings.Contains(string(data), "profile") || x.Code != "ok" || len(x.Plans) != 2 || len(x.Measurements) != 2 {
		t.Fatal("bad plan handoff")
	}
	for _, v := range []Result{ask(Locks{"treble_db"}, nil), ask(nil, &Target{Style: "clean", Treble: "balanced"})} {
		if v.Code != "ok" || v.ProfileChange == nil || v.ProfileChange.Field != "bass_db" || v.ProfileChange.Delta != -1 {
			t.Fatal(v)
		}
	}
	// Cutting bass can increase relative treble even when its knob is unchanged.
	if x := ask(nil, &Target{Style: "warm"}); x.Code != "no_profile_suggestion" || x.PlanResult != nil || len(x.Measurements) != 2 || x.Measurements[1].TargetCheck == nil || x.Measurements[1].TargetCheck.Treble != "opposite" {
		t.Fatal("missed target conflict", x)
	}
	if x := ask(Locks{"bass_db"}, &Target{Style: "warm"}); x.Code != "no_profile_suggestion" || x.PlanResult != nil || x.ProfileChange != nil {
		t.Fatal(x)
	}
	if x := ask(nil, &Target{Style: "invalid"}); x.Code != "invalid_request" {
		t.Fatal(x)
	}
	base.Treble = 14
	if x := ask(nil, nil); x.Code != "comparison_unavailable" || len(x.Measurements) != 2 || x.Measurements[0].Code != "clipped" || x.PlanResult != nil || x.ProfileChange != nil {
		t.Fatal("unsafe suggestion", x)
	}
	base.Gain = -24
	if x := ask(nil, nil); x.ProfileChange == nil || x.ProfileChange.Field != "bass_db" {
		t.Fatal(x)
	}
}

func TestProfileSuggestionSelectedDI(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for range 3 {
		profileVote(t, library.ToneVote{-1, 0, 0, 0})
	}
	original := dsp.Edit{Gate: dsp.DefaultGate()}
	edited := original
	edited.Master.Middle = 2
	edit, err := ShareEdit(base, original, edited)
	if err != nil {
		t.Fatal(err)
	}
	id := selectFeedbackDI(t, steppedDI())
	req, _ := json.Marshal(map[string]any{"suggest": map[string]any{"edit_id": edit, "selection_id": id, "bpm": 96}})
	if r := ExecuteProfile(t.Context(), req, false); r.Code != "invalid_request" || r.DI != nil {
		t.Fatal(r)
	}
	r := ExecuteProfile(t.Context(), req, true)
	checkRender(t, r, map[string]any{"bpm": 96.0}, map[string]any{"bpm": 96.0, "drive_2x": false, "tail_ms": 0.0})
	if r.Code != "ok" || r.ProfileChange == nil || r.DI == nil || r.DI.ID != id || len(r.Measurements) != 2 || r.Measurements[1].Settings.Middle != 2 || r.Measurements[1].Settings.Bass != -1 || r.Measurements[1].Contrast == nil || r.PlanResult == nil {
		t.Fatal(r)
	}
	if recording.ClearDI() != nil || r.CheckDI().Code != "di_not_selected" || ExecuteProfile(t.Context(), req, true).Code != "di_not_selected" {
		t.Fatal("DI revocation")
	}
	if ClearEdit() != nil || r.CheckEdit().Code != "edit_unavailable" {
		t.Fatal("edit revocation")
	}
}

func TestProfileSuggestionBatchAndTies(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for range 3 {
		profileVote(t, library.ToneVote{-1, 1, 1, -1})
	}
	batch, err := store([]PlanSpec{base})
	if err != nil {
		t.Fatal(err)
	}
	data, _ := json.Marshal(map[string]any{"suggest": map[string]any{"batch": batch, "stage_slot": 1}})
	r := ExecuteProfile(t.Context(), data, false)
	if r.Code != "ok" || r.ProfileChange == nil || r.ProfileChange.Field != "bass_db" || r.ProfileChange.Delta != -1 || LatestBatchID() != batch {
		t.Fatal(r)
	}
	// Stage only the plan_result in the isolated test cache.
	payload, _ := json.Marshal(r.PlanResult)
	checked := Execute(t.Context(), "evaluate", payload)
	checked.Stage()
	if checked.Code != "ok" || checked.Batch == "" || checked.Batch == batch || len(checked.Measurements) != 2 || checked.Measurements[1].Slot != 2 {
		t.Fatal("stage handoff", checked)
	}
	for _, q := range []string{`{}`, `{"edit_id":"ABCDEFGHIJKL","batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","stage_slot":1}`, `{"edit_id":"ABCDEFGHIJKL","locked":["bass_db","bass_db"]}`, `{"edit_id":"ABCDEFGHIJKL","selection_id":""}`, `{"edit_id":"ABCDEFGHIJKL","target":{"style":"invalid"}}`} {
		if x := ExecuteProfile(t.Context(), []byte(`{"suggest":`+q+`}`), true); x.Code != "invalid_request" || x.Profile != nil || x.PlanResult != nil {
			t.Fatal(q, x)
		}
	}
}
