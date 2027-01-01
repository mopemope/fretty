package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/recording"
)

func selectFeedbackDI(t *testing.T, x []float32) string {
	t.Helper()
	if err := recording.SelectDI(referenceFile(t, x)); err != nil {
		t.Fatal(err)
	}
	id, _, err := recording.SelectedDI("")
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func TestDIFeedbackEdit(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	original := dsp.Edit{Gate: dsp.DefaultGate()}
	edit := original
	edit.Master.Middle = 2
	eid, err := ShareEdit(base, original, edit)
	if err != nil {
		t.Fatal(err)
	}
	id := selectFeedbackDI(t, steppedDI())
	request := fmt.Appendf(nil, `{"edit_id":%q,"selection_id":%q,"locked":["middle_db"],"issues":["harsh"]}`, eid, id)
	if x := Execute(t.Context(), "feedback", request); x.Code != "invalid_request" {
		t.Fatal(x)
	}
	r := ExecuteDI(t.Context(), "feedback", request)
	if r.Code != "ok" || r.DI == nil || r.DI.ID != id || r.PlanResult == nil || len(r.PlanResult.Plans) != 3 || len(r.Measurements) != 3 || len(r.Feedback) != 1 || LatestBatchID() != "" {
		t.Fatal(r)
	}
	for i, m := range r.Measurements {
		if m.Settings.Middle != 2 || m.Settings.Treble != -i || m.Contrast == nil || len(m.Sections) != 0 || i > 0 && m.Relative == nil {
			t.Fatal(i, m)
		}
	}
	data, _ := json.Marshal(r.PlanResult)
	if strings.Contains(string(data), eid) || strings.Contains(string(data), id) || Execute(t.Context(), "evaluate", data).Code != "ok" {
		t.Fatal("invalid handoff")
	}
	comparison, _ := json.Marshal(diRequest{ID: id, Mode: "settings", Plans: r.PlanResult.Plans})
	ev := ExecuteDI(t.Context(), "di_evaluate", comparison)
	if ev.Code != "ok" || len(ev.Measurements) != 3 || len(ev.Plans) != 0 {
		t.Fatal(ev)
	}
	for i, m := range ev.Measurements {
		if m.RigMatch == nil || m.RigMatch.Source != "selected_di" || m.RigMatch.Before != m.LUFS {
			t.Fatal(m.RigMatch)
		}
		if m.Left != r.Measurements[i].Left || m.Right != r.Measurements[i].Right || !reflect.DeepEqual(m.Relative, r.Measurements[i].Relative) {
			t.Fatal(i, m)
		}
	}
	if err := ClearEdit(); err != nil || r.CheckEdit().Code != "edit_unavailable" {
		t.Fatal("revoked edit", err)
	}
	selectFeedbackDI(t, steppedDI())
	if r.CheckDI().Code != "di_changed" || ExecuteDI(t.Context(), "feedback", request).Code != "di_changed" {
		t.Fatal("stale selection")
	}
}

func TestDIFeedbackUsesTakeBeforeFiltering(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base.Version = 4
	base.FX = &Effects{FX: dsp.FX{Compressor: dsp.Compressor{Enabled: true, Threshold: -6, Ratio: 4, Attack: 10, Release: 150}}}
	request := func(id string) Result {
		data, _ := json.Marshal(map[string]any{"base": base, "issues": []string{"too_compressed"}, "selection_id": id})
		return ExecuteDI(t.Context(), "feedback", data)
	}
	if r := feedbackFromPlan(t, base, "too_compressed"); r.Code != "no_measurable_change" {
		t.Fatal(r)
	}
	if r := request(selectFeedbackDI(t, steppedDI())); r.Code != "no_measurable_change" || r.PlanResult != nil || r.DI == nil || strings.Contains(strings.Join(r.Hints, " "), "synthetic phrase") {
		t.Fatal(r)
	}
	x := steppedDI()
	for i := range x {
		x[i] *= 7
	}
	if r := request(selectFeedbackDI(t, x)); r.Code != "ok" || r.PlanResult == nil || len(r.Feedback) != 1 || r.Count != 3 {
		t.Fatal(r)
	}
	x[0] = 1
	if r := request(selectFeedbackDI(t, x)); r.Code != "di_clipped" || r.PlanResult != nil {
		t.Fatal(r)
	}
	clear(x)
	if r := request(selectFeedbackDI(t, x)); r.Code != "no_comparable_audio" || r.PlanResult != nil {
		t.Fatal(r)
	}
}
