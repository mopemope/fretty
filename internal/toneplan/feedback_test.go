package toneplan

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestFeedbackAfterPlaying(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	base.Version, base.Middle, base.GateDB = 4, 1, -55
	base.Steps = []Adjustment{{"treble_db", 2}}
	base.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 380, Mix: .18, Feedback: .24, KeepDry: true}}}
	batch, err := store([]PlanSpec{{Version: 1, Amp: base.Amp}, base})
	if err != nil {
		t.Fatal(err)
	}
	data := fmt.Appendf(nil, `{"batch":%q,"stage_slot":2,"issues":["harsh","buried","too_much_delay"]}`, batch)
	r := Execute(t.Context(), "feedback", data)
	if r.Code != "ok" || r.PlanResult == nil || r.Count != 3 || len(r.Measurements) != 3 || r.Batch != "" {
		t.Fatal(r)
	}
	if len(r.Feedback) != 3 || r.Feedback[0].Issue != "harsh" || r.Feedback[0].Control != "treble_db" || r.Feedback[0].Before != 2 ||
		!slices.Equal(r.Feedback[0].After, []float32{1, 0}) || !slices.Equal(r.Feedback[1].After, []float32{2, 3}) ||
		!slices.Equal(r.Feedback[2].After, []float32{.15, .12}) {
		t.Fatal(r.Feedback)
	}
	for i, m := range r.Measurements {
		v := m.Settings
		if v.Treble != 2-i || v.Middle != 1+i || v.Gate != base.GateDB || v.Gain != 0 || v.Bass != 0 || v.FX.Delay.TimeMS != 380 || v.FX.Delay.Feedback != .24 || !v.FX.Delay.KeepDry || !r.PlanResult.Plans[i].sameAssets(base) {
			t.Fatal(i, v)
		}
		if i > 0 && (m.Relative == nil || m.Relative.Reference != 1 || v.FX.Delay.Mix != r.Feedback[2].After[i-1] || v.FX.Delay.Mix >= r.Measurements[i-1].Settings.FX.Delay.Mix) {
			t.Fatal(i, m)
		}
	}
	b, _ := json.Marshal(r.PlanResult)
	ev := Execute(t.Context(), "evaluate", b)
	if ev.Code != "ok" || ev.Count != 3 {
		t.Fatal(ev)
	}
	for i, m := range ev.Measurements {
		if m.Left != r.Measurements[i].Left || m.Right != r.Measurements[i].Right {
			t.Fatal("render mismatch", i)
		}
	}
	next := feedbackFromPlan(t, r.PlanResult.Plans[1], "boomy")
	if next.Code != "ok" || *next.Measurements[0].Settings != *r.Measurements[1].Settings || next.Measurements[2].Settings.Bass != -2 {
		t.Fatal(next)
	}
	r.Stage()
	if LatestBatchID() != batch || r.Batch != "" {
		t.Fatal("staged feedback without approval")
	}
}

func feedbackFromPlan(t *testing.T, base PlanSpec, issues ...string) Result {
	t.Helper()
	b, err := json.Marshal(map[string]any{"base": base, "issues": issues})
	if err != nil {
		t.Fatal(err)
	}
	return Execute(t.Context(), "feedback", b)
}

func TestFeedbackEffectsAndLimits(t *testing.T) {
	dir, c, base := fixture(t)
	guideModelDir(t, dir)
	path := filepath.Join(dir, "test.wav")
	if err := os.WriteFile(path, testCab, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := c.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	ir := Search(c, Query{Kind: "ir"}).Assets[0]
	base.Version = 4
	base.FX = &Effects{Room: RoomIR{ID: ir.ID, SHA: ir.SHA, Role: "reverb", Mix: .08}}
	base.FX.Chorus = dsp.Chorus{Enabled: true, Rate: 1, Depth: 40, Mix: .99}
	base.FX.Compressor = dsp.Compressor{Enabled: true, Threshold: -18, Ratio: 4, Attack: 10, Release: 120}
	r := feedbackFromPlan(t, base, "too_compressed", "too_much_room", "too_little_chorus")
	if r.Code != "ok" || r.Count != 2 || len(r.Feedback) != 3 {
		t.Fatal(r)
	}
	want := *base.FX
	want.Chorus.Mix, want.Room.Mix, want.Compressor.Threshold = 1, .06, -16
	if r.Measurements[1].Settings.FX != want || len(r.Feedback[0].After) != 1 || len(r.Feedback[1].After) != 1 {
		t.Fatal(r.Feedback, r.Measurements[1].Settings)
	}
	base.FX.Room.SHA = strings.Repeat("0", 64)
	if x := feedbackFromPlan(t, base, "too_little_room"); x.Code != Changed.Error() || x.PlanResult != nil {
		t.Fatal(x)
	}

	base.Version, base.FX, base.Treble = 3, nil, -14
	r = feedbackFromPlan(t, base, "too_clean", "harsh")
	if r.Code != "ok" || r.Count != 2 || r.Measurements[1].Settings.Gain != 1 || r.Measurements[1].Settings.Treble != -15 {
		t.Fatal(r)
	}
	base.Treble = -15
	if x := feedbackFromPlan(t, base, "too_clean", "harsh"); x.Code != outOfRange.Error() || x.PlanResult != nil || x.Count != 0 {
		t.Fatal(x)
	}
	base.GateDB = -1
	if x := feedbackFromPlan(t, base, "gate_leaks_noise"); x.Code != outOfRange.Error() {
		t.Fatal(x)
	}
	base.GateDB = -48
	r = feedbackFromPlan(t, base, "gate_cuts_tail", "too_distorted", "thin")
	if r.Code != "ok" || r.Count != 3 || r.Measurements[2].Settings.Gate != -50 || r.Measurements[2].Settings.Gain != -2 || r.Measurements[2].Settings.Bass != 2 {
		t.Fatal(r)
	}
}

func TestFeedbackRejectsAmbiguity(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	for _, issues := range [][]string{{}, {"harsh", "dull"}, {"thin", "thin"}, {"good"}, {"buried", "dull", "thin", "too_clean"}} {
		if r := feedbackFromPlan(t, base, issues...); r.Code != Invalid.Error() || len(r.Hints) == 0 {
			t.Fatal(issues, r)
		}
	}
	for _, issue := range []string{"gate_cuts_tail", "too_dynamic", "too_little_chorus", "too_much_room", "too_little_delay"} {
		if r := feedbackFromPlan(t, base, "thin", issue); r.Code != "inactive_control" || r.PlanResult != nil || r.Count != 0 {
			t.Fatal(issue, r)
		}
	}
	raw, _ := json.Marshal(base)
	for _, extra := range []string{`"comment":"private"`, `"batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","stage_slot":2`, `"stage_slot":1`, `"stage":true`} {
		data := fmt.Appendf(nil, `{"base":%s,"issues":["harsh"],%s}`, raw, extra)
		if r := Execute(t.Context(), "feedback", data); r.Code != Invalid.Error() {
			t.Fatal(r)
		}
	}
	unavailable := []byte(`{"batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","stage_slot":2,"issues":["boomy"]}`)
	if r := Execute(t.Context(), "feedback", unavailable); r.Code != baseUnavailable.Error() {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := Execute(ctx, "feedback", unavailable); r.Code != cancelled.Error() {
		t.Fatal(r)
	}
	base.Version = 4
	base.FX = &Effects{FX: dsp.FX{Compressor: dsp.Compressor{Enabled: true, Threshold: -18, Ratio: 1, Attack: 10, Release: 100}}}
	if r := feedbackFromPlan(t, base, "too_compressed"); r.Code != "inactive_control" {
		t.Fatal(r)
	}
	base.Reason = "unverified"
	if r := feedbackFromPlan(t, base, "dull"); r.Code != Invalid.Error() {
		t.Fatal(r)
	}
}
