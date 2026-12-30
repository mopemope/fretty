package toneplan

import (
	"encoding/json/v2"
	"reflect"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/recording"
)

func measurePlans(t *testing.T, plans []PlanSpec, opts map[string]any) Result {
	t.Helper()
	args := map[string]any{"version": 1, "count": len(plans), "code": "ok", "plans": plans}
	for k, v := range opts {
		args[k] = v
	}
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	return Execute(t.Context(), "evaluate", raw)
}

// Check the wire format, including explicit false and zero and omitted keys.
func checkRender(t *testing.T, r Result, requested, effective map[string]any) {
	t.Helper()
	raw, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]any
	if err := json.Unmarshal(raw, &fields); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]map[string]any{"render": requested, "effective_render": effective} {
		got, present := fields[name]
		if present != (want != nil) || present && !reflect.DeepEqual(got, want) {
			t.Fatalf("%s: got %v, want %v", name, got, want)
		}
		if plan, ok := fields["plan_result"].(map[string]any); ok {
			if _, leaked := plan[name]; leaked {
				t.Fatalf("%s leaked into plan_result", name)
			}
		}
	}
}

func TestMeasureDefaults(t *testing.T) {
	dir, _, plan := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	plan.Version = 4
	plan.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 250, Sync: "1/8.", Mix: .18}}}
	plans := []PlanSpec{plan}
	defaults := map[string]any{"bpm": 120.0, "drive_2x": false, "tail_ms": 0.0}
	for _, partial := range []map[string]any{
		{"drive_2x": false},
		{"tail_ms": 0.0},
		{"drive_2x": false, "tail_ms": 0.0},
	} {
		r := measurePlans(t, plans, partial)
		checkRender(t, r, partial, defaults)
		if r.Code != "ok" || len(r.Measurements) != 1 || r.Measurements[0].DelayFrames != 0 {
			t.Fatal("implicit tempo should not add delay_frames", r.Code)
		}
		r.Stage()
		if r.Code != "invalid_request" || r.Batch != "" {
			t.Fatal("explicit defaults should not stage")
		}
	}
	explicit := measurePlans(t, plans, defaults)
	checkRender(t, explicit, defaults, defaults)
	if explicit.Code != "ok" || explicit.Measurements[0].DelayFrames != 18000 {
		t.Fatal(explicit.Code)
	}
	other := measurePlans(t, plans, map[string]any{"bpm": 96})
	checkRender(t, other, map[string]any{"bpm": 96.0}, map[string]any{"bpm": 96.0, "drive_2x": false, "tail_ms": 0.0})
	plain := measurePlans(t, plans, nil)
	checkRender(t, plain, nil, nil)
	if plain.Code != "ok" || plain.Measurements[0].DelayFrames != 0 || plain.Measurements[0].Left != explicit.Measurements[0].Left || plain.Measurements[0].Left == other.Measurements[0].Left {
		t.Fatal("unexpected default or inherited tempo")
	}
}

func TestMeasureDrive2x(t *testing.T) {
	dir, c, flat := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	wet := flat
	wet.Version = 4
	wet.FX = &Effects{FX: dsp.FX{Drive: dsp.Drive{Enabled: true, GainDB: 18, TightHz: 100, ToneHz: 5500, LevelDB: -12, Mix: 75}}}
	plans := []PlanSpec{flat, wet, wet}
	a := measurePlans(t, plans, nil)
	b := measurePlans(t, plans, map[string]any{"drive_2x": true})
	if a.Render != nil || b.Render == nil || b.Render.Drive2x == nil || !*b.Render.Drive2x || a.Code != "ok" || b.Code != "ok" || len(b.Measurements) != 3 {
		t.Fatal(a.Code, b.Code)
	}
	if !reflect.DeepEqual(a.Plans, b.Plans) || !reflect.DeepEqual(a.Measurements[0].Sections, b.Measurements[0].Sections) || a.Measurements[1].Left == b.Measurements[1].Left || b.Measurements[2].IdenticalTo != 2 {
		t.Fatal("wrong alignment, quality or duplicate detection")
	}
	p, err := Resolve(c, wet, config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	p.Rig.Drive2x = true
	// Exact equality: both paths use the same DSP, input, alignment and meters.
	verify := func(dry []float32, m Measurement) {
		t.Helper()
		ref, err := RenderRig(t.Context(), p, dry, nil, 1, 120, 0)
		if err != nil || ref.Delay != 48 || ref.Left != m.Left || ref.Right != m.Right || ref.TruePeak != m.TruePeak {
			t.Fatal(err, ref.Delay, ref.Left, m.Left)
		}
	}
	verify(evaluationRiff(), b.Measurements[1])
	id := selectFeedbackDI(t, steppedDI())
	_, dry, err := recording.SelectedDI(id)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"plans": plans[:2], "selection_id": id, "mode": "settings", "drive_2x": true})
	di := ExecuteDI(t.Context(), "di_evaluate", raw)
	if di.Code != "ok" || len(di.Measurements) != 2 {
		t.Fatal(di.Code)
	}
	verify(dry, di.Measurements[1])
	requested := map[string]any{"drive_2x": true}
	effective := map[string]any{"drive_2x": true, "bpm": 120.0, "tail_ms": 0.0}
	checkRender(t, b, requested, effective)
	checkRender(t, di, requested, effective)
	for _, op := range []string{"compare", "feedback", "di_feedback"} {
		args := map[string]any{"drive_2x": true}
		if op == "compare" {
			args["picks"] = []map[string]PlanSpec{{"base": wet}, {"base": flat}}
		} else {
			args["base"] = wet
			args["issues"] = []string{"harsh"}
		}
		if op == "di_feedback" {
			args["selection_id"] = id
		}
		data, _ := json.Marshal(args)
		var r Result
		if op == "di_feedback" {
			r = ExecuteDI(t.Context(), "feedback", data)
		} else {
			r = Execute(t.Context(), op, data)
		}
		if r.Code != "ok" || r.Render == nil || r.PlanResult == nil || r.PlanResult.Render != nil {
			t.Fatal(op, r.Code)
		}
		checkRender(t, r, requested, effective)
		if op == "di_feedback" {
			verify(dry, r.Measurements[0])
		} else {
			verify(evaluationRiff(), r.Measurements[0])
		}
	}
	missing := wet
	missing.Amp.SHA = "0000000000000000000000000000000000000000000000000000000000000000"
	staged, _ := json.Marshal(map[string]any{"code": "ok", "version": 1, "count": 1, "plans": []PlanSpec{missing}, "drive_2x": false})
	if r := Execute(t.Context(), "stage", staged); r.Code != "invalid_request" || len(r.Measurements) != 0 {
		t.Fatal("override must fail before resolving missing NAM", r.Code)
	}
	if r := measurePlans(t, plans, map[string]any{"drive_2x": 2}); r.Code != "invalid_request" {
		t.Fatal(r.Code)
	}
}

func TestMeasureTempo(t *testing.T) {
	dir, c, flat := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	synced := flat
	synced.Version = 4
	synced.FX = &Effects{FX: dsp.FX{Drive: dsp.Drive{Enabled: true, GainDB: 6, ToneHz: 5500, LevelDB: -6, Mix: 45}, Delay: dsp.Delay{Enabled: true, TimeMS: 375, Sync: "1/8.", Mix: .35, Feedback: .3}}}
	fixed := synced
	fixed.FX = new(*synced.FX)
	fixed.FX.Delay.Sync = ""
	plans := []PlanSpec{synced, fixed}
	defaultResult := measurePlans(t, plans, nil)
	if defaultResult.Code != "ok" || defaultResult.Measurements[1].IdenticalTo != 1 {
		t.Fatal("default sync should match 375 ms", defaultResult.Code)
	}
	for _, bpm := range []int{40, 96, 120, 127, 240} {
		r := measurePlans(t, plans, map[string]any{"bpm": bpm})
		if r.Code != "ok" || len(r.Measurements) != 2 {
			t.Fatal(bpm, r.Code)
		}
		if r.Render == nil || r.Render.BPM == nil || *r.Render.BPM != bpm || r.Measurements[0].DelayFrames != (2160000+bpm/2)/bpm || r.Measurements[1].DelayFrames != 18000 {
			t.Fatal("delay frames", bpm, r.Render)
		}
		if (r.Measurements[1].IdenticalTo == 1) != (bpm == 120) || r.Measurements[1].Left != defaultResult.Measurements[1].Left {
			t.Fatal("sync or fixed delay", bpm)
		}
	}
	for _, bad := range []any{0, 39, 241, 88.5, "100", nil} {
		if r := measurePlans(t, plans, map[string]any{"bpm": bad}); r.Code != "invalid_request" {
			t.Fatal(bad, r.Code)
		}
	}
	id := selectFeedbackDI(t, steppedDI())
	_, dry, err := recording.SelectedDI(id)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Resolve(c, synced, config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	p.Rig.Drive2x = true
	raw, _ := json.Marshal(map[string]any{"plans": plans, "selection_id": id, "mode": "settings", "bpm": 96, "drive_2x": true})
	di := ExecuteDI(t.Context(), "di_evaluate", raw)
	if di.Code != "ok" || len(di.Measurements) != 2 {
		t.Fatal(di.Code)
	}
	ref, err := RenderRig(t.Context(), p, dry, nil, 1, 96, 0)
	if err != nil || di.Measurements[0].DelayFrames != 22500 || di.Measurements[0].Left != ref.Left || di.Measurements[0].TruePeak != ref.TruePeak {
		t.Fatal("DI sync + Drive", err)
	}
}

func TestMeasureTail(t *testing.T) {
	dir, c, wet := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	wet.Version = 4
	wet.FX = &Effects{FX: dsp.FX{Drive: dsp.Drive{Enabled: true, GainDB: 6, ToneHz: 5500, LevelDB: -6, Mix: 45}, Delay: dsp.Delay{Enabled: true, TimeMS: 375, Sync: "1/8.", Mix: .35, Feedback: .6}}}
	plans := []PlanSpec{wet, wet}
	opts := map[string]any{"bpm": 96, "drive_2x": true}
	base := measurePlans(t, plans, opts)
	opts["tail_ms"] = 0
	zero := measurePlans(t, plans, opts)
	if base.Code != "ok" || zero.Code != "ok" || !reflect.DeepEqual(base.Measurements, zero.Measurements) || zero.Measurements[0].ProbeFrames != 0 || zero.Measurements[0].Tail != nil {
		t.Fatal("zero tail must not probe even with Delay enabled")
	}
	opts["tail_ms"] = 2000
	r := measurePlans(t, plans, opts)
	if r.Code != "ok" || len(r.Measurements) != 2 || r.Measurements[1].IdenticalTo != 1 {
		t.Fatal(r.Code)
	}
	p, err := Resolve(c, wet, config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	p.Rig.Drive2x = true
	verify := func(dry []float32, m Measurement) {
		t.Helper()
		ref, err := RenderRig(t.Context(), p, dry, nil, 1, 96, 2000)
		var fields map[string]any
		data, _ := json.Marshal(m)
		if err != nil || json.Unmarshal(data, &fields) != nil || ref.Left != m.Left || ref.TruePeak != m.TruePeak || ref.Tail.TruePeak == 0 || fields["tail"] == nil || fields["probe_frames"] != float64(22500) || fields["beyond_peak"] != ref.BeyondPeak {
			t.Fatal(err, string(data))
		}
		tail := fields["tail"].(map[string]any)
		if tail["true_peak"] != ref.Tail.TruePeak || tail["full_true_peak"] != ref.Tail.FullPeak || tail["end_peak"] != ref.Tail.EndPeak || tail["clip_samples"] != float64(ref.Tail.Clips) {
			t.Fatal(tail, ref.Tail)
		}
	}
	verify(evaluationRiff(), r.Measurements[0])
	if !reflect.DeepEqual(base.Measurements[0].Sections, r.Measurements[0].Sections) || !reflect.DeepEqual(base.Measurements[0].LUFS, r.Measurements[0].LUFS) {
		t.Fatal("tail changed main interval")
	}
	id := selectFeedbackDI(t, steppedDI())
	_, dry, err := recording.SelectedDI(id)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"plans": plans[:1], "mode": "settings", "selection_id": id, "drive_2x": true, "bpm": 96, "tail_ms": 2000})
	di := ExecuteDI(t.Context(), "di_evaluate", raw)
	if di.Code != "ok" || len(di.Measurements) != 1 {
		t.Fatal(di.Code)
	}
	verify(dry, di.Measurements[0])
	all := map[string]any{"bpm": 96.0, "drive_2x": true, "tail_ms": 2000.0}
	checkRender(t, r, all, all)
	checkRender(t, di, all, all)
	for _, bad := range []any{-1, 5001, 5.5, "100", nil} {
		if res := measurePlans(t, plans, map[string]any{"tail_ms": bad}); res.Code != "invalid_request" {
			t.Fatal(bad, res.Code)
		}
	}
}

func TestMeasureTailBoundaryAndLimits(t *testing.T) {
	var meter levelMeter
	x := []float32{.9}
	meter.add(x, x)
	main := meter
	_, peak := main.finish()
	m := Measurement{Code: "ok", TruePeak: peak}
	if err := m.meterTail(meter, stereo{x, x}); err != nil {
		t.Fatal(err)
	}
	m.checkPeak()
	if m.TruePeak >= 1 || m.Tail.TruePeak >= 1 || m.Tail.Clips != 0 || m.Tail.FullPeak <= 1 || m.Code != "clipped" {
		t.Fatal(m.Code, m.TruePeak, m.Tail)
	}
	m.Code = "ok"
	m.Left.RMS = .1
	m.Tail.FullPeak = .98
	rows := []Measurement{m}
	match(rows)
	if rows[0].Trim == nil || *rows[0].Trim >= 0 {
		t.Fatal("audition ceiling ignored tail")
	}
	dir, _, flat := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	for _, ms := range []int{0, 1, 5000} {
		r := measurePlans(t, []PlanSpec{flat}, map[string]any{"tail_ms": ms})
		if r.Code != "ok" || r.Render == nil || r.Render.TailMS == nil || *r.Render.TailMS != ms || (r.Measurements[0].Tail != nil) != (ms > 0) || r.Measurements[0].ProbeFrames != 0 {
			t.Fatal(ms, r.Code)
		}
	}
}
