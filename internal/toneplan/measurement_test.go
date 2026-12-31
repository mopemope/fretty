package toneplan

import (
	"bytes"
	"encoding/json/v2"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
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
	if _, explicit := requested["nam_factor"]; !explicit && bytes.Contains(raw, []byte(`"oversample_delay_frames":`)) {
		t.Fatal("unexpected latency field without nam_factor")
	}
	if effective != nil {
		defaults := map[string]any{"nam_factor": 1.0, "auto_nam": false, "amp_knob_db": 0.0, "amp_level_trim": false, "amp_level_trim_db": 0.0}
		maps.Copy(defaults, effective)
		effective = defaults
	}
	check, present := fields["audition_check"]
	if present != (effective != nil) {
		t.Fatal("audition_check presence", present)
	}
	if present {
		rows, ok := check.([]any)
		if !ok || len(rows) != 6 {
			t.Fatal("missing playback checks", check)
		}
		for i, key := range []string{"auto_nam", "amp_knob_db", "amp_level_trim", "nam_factor", "drive_2x", "bpm"} {
			row := rows[i].(map[string]any)
			if row["setting"] != key || row["target"] != effective[key] || row["verify"] == nil || row["verify"] == "" {
				t.Fatalf("wrong %s target or instruction: %v", key, row)
			}
		}
		if plan, ok := fields["plan_result"].(map[string]any); ok && plan["audition_check"] != nil {
			t.Fatal("checklist leaked into plan")
		}
	}
	var stage map[string]any
	if effective != nil {
		defaults := map[string]any{"nam_factor": 1.0, "auto_nam": false, "amp_knob_db": 0.0, "amp_level_trim": false, "amp_level_trim_db": 0.0, "drive_2x": false, "bpm": 120.0, "tail_ms": 0.0}
		changed := []any{}
		for _, key := range []string{"nam_factor", "auto_nam", "amp_knob_db", "amp_level_trim", "drive_2x", "bpm", "tail_ms"} {
			if effective[key] != defaults[key] {
				changed = append(changed, key)
			}
		}
		stage = map[string]any{"source": "synthetic_riff", "defaults": defaults, "changed": changed}
	}
	for name, want := range map[string]map[string]any{"render": requested, "effective_render": effective, "stage_check": stage} {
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
		{"nam_factor": 1.0},
		{"amp_knob_db": 0.0},
		{"amp_level_trim": false},
		{"auto_nam": false},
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

func TestStageCheck(t *testing.T) {
	_, plan := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	plan.Version = 4
	plan.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 250, Sync: "1/8.", Mix: .3}}}
	plans := []PlanSpec{plan}
	all := map[string]any{"auto_nam": true, "nam_factor": 2.0, "amp_knob_db": -5.0, "amp_level_trim": true, "drive_2x": true, "bpm": 96.0, "tail_ms": 1000.0}
	r := measurePlans(t, plans, all)
	want := maps.Clone(all)
	want["amp_level_trim_db"] = 2.5
	checkRender(t, r, all, want)
	if r.Code != "ok" || r.Measurements[0].DelayFrames != 22500 {
		t.Fatal(r.Code)
	}

	// Neither the report nor a measured result may be used to publish.
	args := map[string]any{"version": 1, "count": 1, "code": "ok", "plans": plans, "stage_check": r.StageCheck}
	raw, _ := json.Marshal(args)
	for _, op := range []string{"stage", "evaluate"} {
		if bad := Execute(t.Context(), op, raw); bad.Code != "invalid_request" || bad.Batch != "" {
			t.Fatal(op, bad.Code)
		}
	}
	delete(args, "stage_check")
	raw, _ = json.Marshal(args)
	staged := Execute(t.Context(), "stage", raw)
	checkRender(t, staged, nil, nil)
	staged.Stage()
	defaults := r.StageCheck.Defaults
	if staged.Code != "ok" || staged.Batch == "" || staged.Measurements[0].Tail != nil || plan.FX.Delay.Frames(defaults.BPM) != 18000 {
		t.Fatal(staged.Code)
	}
	explicit := measurePlans(t, plans, map[string]any{"bpm": defaults.BPM})
	if explicit.Measurements[0].Left != staged.Measurements[0].Left || explicit.Measurements[0].DelayFrames != 18000 {
		t.Fatal("preflight mismatch")
	}
	r.Render, r.EffectiveRender = nil, nil
	onlyChecklist := r
	onlyChecklist.StageCheck = nil
	onlyChecklist.Stage()
	if onlyChecklist.Code != "invalid_request" || onlyChecklist.Batch != "" {
		t.Fatal("published checklist")
	}
	r.AuditionCheck = nil
	r.Stage()
	if r.Code != "invalid_request" || r.Batch != "" {
		t.Fatal("published report")
	}
}

func TestAuditionCheck(t *testing.T) {
	dir, c, plan := fixture(t)
	guideModelDir(t, dir)
	r := measurePlans(t, []PlanSpec{plan}, map[string]any{"drive_2x": true, "amp_knob_db": 3, "amp_level_trim": true})
	if r.Code != "ok" || len(r.AuditionCheck) != 6 {
		t.Fatal(r.Code)
	}
	// Compare fresh AI and F4 resolution with the playback reminders.
	for _, draft := range []bool{false, true} {
		var base config.Preset
		if draft {
			base.Rig = &dsp.Rig{Drive2x: true, Blocks: []dsp.Block{{AmpGain: dsp.AmpGain{DB: 3, Compensate: true}}}}
		}
		p, err := Resolve(c, r.Plans[0], base)
		if err != nil || p.Rig.Drive2x != draft || p.Rig.Blocks[0].AmpGain != (dsp.AmpGain{}) {
			t.Fatal("unexpected load settings", draft, err)
		}
	}
	raw, _ := json.Marshal(map[string]any{"version": 1, "count": 1, "code": "ok", "plans": r.Plans, "audition_check": r.AuditionCheck})
	if bad := Execute(t.Context(), "stage", raw); bad.Code != "invalid_request" || bad.Batch != "" {
		t.Fatal(bad.Code)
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

// Use a private model and config so no machine calibration is needed.
func calibratedPlan(t *testing.T, reference string) (*library.Catalog, PlanSpec) {
	t.Helper()
	dir := t.TempDir()
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	if reference != "" {
		data = append([]byte(`{"metadata":{"input_level_dbu":`+reference+`},`), data[1:]...)
	}
	if err := os.WriteFile(filepath.Join(dir, "amp.nam"), data, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := Search(c, Query{}).Assets[0].Ref
	a.Role = "amp_cab"
	return c, PlanSpec{Version: 1, Amp: a}
}

func setDeviceReference(t *testing.T, value string) {
	t.Helper()
	path, err := config.UserPath()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte("[audio]"), []byte("[audio]\nauto_nam_dbu = "+value), 1)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
}

func TestMeasureAutoNAM(t *testing.T) {
	c, base := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	manual := base
	manual.Gain = -1
	plans := []PlanSpec{base, manual}
	plain := measurePlans(t, plans, nil)
	req := map[string]any{"auto_nam": true}
	r := measurePlans(t, plans, req)
	if r.Code != "ok" || plain.Code != "ok" {
		t.Fatal(r.Code, plain.Code)
	}
	checkRender(t, r, req, map[string]any{"auto_nam": true, "drive_2x": false, "bpm": 120.0, "tail_ms": 0.0})
	if r.Measurements[0].Left == plain.Measurements[0].Left || r.Measurements[1].Left != plain.Measurements[1].Left {
		t.Fatal("manual override or calibration")
	}
	verify := func(r Result, dry []float32) {
		t.Helper()
		if r.Code != "ok" || len(r.Measurements) != 2 {
			t.Fatal(r.Code)
		}
		for i, plan := range plans {
			p, err := Resolve(c, plan, config.Preset{})
			if err != nil {
				t.Fatal(err)
			}
			ref, err := RenderRig(t.Context(), p, dry, new(0.0), 1, 120, 0)
			m := r.Measurements[i]
			if err != nil || m.Left != ref.Left || m.Right != ref.Right || m.TruePeak != ref.TruePeak {
				t.Fatal(err, i, m.Left, ref.Left)
			}
			data, _ := json.Marshal(m)
			var row map[string]any
			if json.Unmarshal(data, &row) != nil || row["input_trim"] != ref.InputTrim || row["auto_nam_db"] != []float64{-4, 0}[i] {
				t.Fatal(i, ref.InputTrim, row["input_trim"], row["auto_nam_db"])
			}
		}
	}
	verify(r, evaluationRiff())
	if err := ChangeGuitar("set", Guitar{Name: "My Telecaster"}); err != nil {
		t.Fatal(err)
	}
	guitar := ExecuteGuitar(t.Context(), []byte("{}"), false).Guitar
	if guitar == nil {
		t.Fatal("missing guitar")
	}
	suggest, _ := json.Marshal(map[string]any{"suggest": map[string]any{"base": base, "guitar_id": guitar.ID, "auto_nam": true}})
	suggestion := ExecuteGuitar(t.Context(), suggest, false)
	if suggestion.Code != "ok" || suggestion.PlanResult == nil || suggestion.Measurements[0].Left != r.Measurements[0].Left {
		t.Fatal(suggestion.Code)
	}
	checkRender(t, suggestion, req, map[string]any{"auto_nam": true, "drive_2x": false, "bpm": 120.0, "tail_ms": 0.0})
	id := selectFeedbackDI(t, steppedDI())
	_, dry, err := recording.SelectedDI(id)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"plans": plans, "selection_id": id, "mode": "settings", "auto_nam": true})
	verify(ExecuteDI(t.Context(), "di_evaluate", raw), dry)
	for _, opts := range []map[string]any{nil, {"auto_nam": false}} {
		off := measurePlans(t, plans, opts)
		if !reflect.DeepEqual(off.Measurements, plain.Measurements) {
			t.Fatal("inherited correction")
		}
	}
	for _, opts := range []map[string]any{{"auto_nam": 0}, {"auto_nam": nil}, {"auto_nam_dbu": 4}} {
		if x := measurePlans(t, plans, opts); x.Code != "invalid_request" {
			t.Fatal(x.Code)
		}
	}
}

func TestMeasureAutoNAMFallbacks(t *testing.T) {
	t.Run("invalid device config", func(t *testing.T) {
		_, p := calibratedPlan(t, "0")
		setDeviceReference(t, "41")
		r := measurePlans(t, []PlanSpec{p}, map[string]any{"auto_nam": true})
		if r.Code != "config_error" || len(r.Measurements) != 0 || r.EffectiveRender != nil {
			t.Fatal(r.Code)
		}
	})
	for _, tc := range []struct{ model, device, label string }{
		{"", "0", "No NAM ref"},
		{"2", "", "No device ref"},
		{"-13", "0", "Over +12 dB limit"},
		{"0", "0", "Auto +0.00 dB"},
		{"41", "0", "Invalid reference"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			_, p := calibratedPlan(t, tc.model)
			if tc.device != "" {
				setDeviceReference(t, tc.device)
			}
			plans := []PlanSpec{p}
			r := measurePlans(t, plans, map[string]any{"auto_nam": true})
			if r.Code != "ok" || len(r.Measurements) != 1 {
				t.Fatal(r.Code)
			}
			m := r.Measurements[0]
			if m.InputTrim != tc.label || m.AutoNAMDB == nil || *m.AutoNAMDB != 0 || m.Left != measurePlans(t, plans, nil).Measurements[0].Left {
				t.Fatal(m.InputTrim, m.AutoNAMDB)
			}
		})
	}
}

func TestMeasureAmpGain(t *testing.T) {
	c, base := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	id := selectFeedbackDI(t, steppedDI())
	_, dry, err := recording.SelectedDI(id)
	if err != nil {
		t.Fatal(err)
	}
	plans := []PlanSpec{base}
	plain := measurePlans(t, plans, map[string]any{"auto_nam": true})
	if plain.Code != "ok" {
		t.Fatal(plain.Code)
	}
	for _, tc := range []struct {
		db   int
		trim bool
		wet  float64
	}{
		{-12, true, 6}, {5, true, -2.5}, {5, false, 0}, {12, true, -6}, {0, true, 0},
	} {
		req := map[string]any{"amp_knob_db": float64(tc.db), "amp_level_trim": tc.trim, "auto_nam": true}
		r := measurePlans(t, plans, req)
		if r.Code != "ok" {
			t.Fatal(tc, r.Code)
		}
		want := maps.Clone(req)
		want["amp_level_trim_db"] = tc.wet
		want["bpm"], want["tail_ms"], want["drive_2x"] = 120.0, 0.0, false
		checkRender(t, r, req, want)
		p, err := Resolve(c, base, config.Preset{})
		if err != nil {
			t.Fatal(err)
		}
		p.Rig.Blocks[0].AmpGain = dsp.AmpGain{DB: tc.db, Compensate: tc.trim}
		verify := func(result Result, x []float32) {
			t.Helper()
			if result.Code != "ok" || len(result.Measurements) != 1 {
				t.Fatal(tc, result.Code)
			}
			ref, err := RenderRig(t.Context(), p, x, new(0.0), 1, 120, 0)
			m := result.Measurements[0]
			if err != nil || ref.Left != m.Left || ref.Right != m.Right || ref.TruePeak != m.TruePeak || m.AutoNAMDB == nil || *m.AutoNAMDB != -4 || m.Settings.Gain != 0 {
				t.Fatal(tc, err, ref.Left, m.Left, m.InputTrim)
			}
		}
		verify(r, evaluationRiff())
		args := maps.Clone(req)
		args["plans"], args["selection_id"], args["mode"] = plans, id, "settings"
		raw, _ := json.Marshal(args)
		verify(ExecuteDI(t.Context(), "di_evaluate", raw), dry)
		if (tc.db == 0) != (r.Measurements[0].Left == plain.Measurements[0].Left) {
			t.Fatal("unexpected GAIN response", tc)
		}
		if !reflect.DeepEqual(r.Plans, plain.Plans) {
			t.Fatal("knob changed plan")
		}
	}
	for _, bad := range []map[string]any{
		{"amp_knob_db": -13}, {"amp_knob_db": 13}, {"amp_knob_db": 0.5}, {"amp_knob_db": nil}, {"amp_level_trim": 1}, {"amp_level_trim_db": -2},
	} {
		if r := measurePlans(t, plans, bad); r.Code != "invalid_request" {
			t.Fatal(bad, r.Code)
		}
	}
}

func TestMeasureNAMFactor(t *testing.T) {
	c, plan := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	plan.Version = 4
	plan.FX = &Effects{FX: dsp.FX{
		Drive: dsp.Drive{Enabled: true, GainDB: 6, ToneHz: 5500, LevelDB: -6, Mix: 45},
		Delay: dsp.Delay{Enabled: true, TimeMS: 375, Sync: "1/8.", Mix: .35, Feedback: .3},
	}}
	plans := []PlanSpec{plan}
	id := selectFeedbackDI(t, steppedDI())
	_, dry, err := recording.SelectedDI(id)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Resolve(c, plan, config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	p.Rig.Blocks[0].AmpGain = dsp.AmpGain{DB: 3, Compensate: true}
	for _, tc := range []struct {
		factor int
		drive  bool
		delay  int
	}{
		{1, false, 0}, {2, false, 48}, {4, false, 48},
		{1, true, 48}, {2, true, 96}, {4, true, 96},
	} {
		p.Rig.Drive2x = tc.drive
		opts := map[string]any{"nam_factor": float64(tc.factor), "drive_2x": tc.drive, "auto_nam": true, "amp_knob_db": 3.0, "amp_level_trim": true, "bpm": 96.0, "tail_ms": 500.0}
		effective := maps.Clone(opts)
		effective["amp_level_trim_db"] = -1.5
		verify := func(r Result, x []float32) {
			t.Helper()
			if r.Code != "ok" || len(r.Measurements) != 1 {
				t.Fatal(tc, r.Code)
			}
			checkRender(t, r, opts, effective)
			m := r.Measurements[0]
			data, _ := json.Marshal(m)
			var row map[string]any
			if json.Unmarshal(data, &row) != nil || row["oversample_delay_frames"] != float64(tc.delay) {
				t.Fatal(tc, row["oversample_delay_frames"])
			}
			// The same DSP on the same input must agree exactly, including
			// the flush across the main/tail boundary and the next delay tap.
			ref, err := RenderRig(t.Context(), p, x, new(0.0), tc.factor, 96, 500)
			if err != nil || ref.Factor != tc.factor || ref.Delay != tc.delay || ref.Left != m.Left || ref.Right != m.Right || ref.TruePeak != m.TruePeak || m.DelayFrames != 22500 || m.ProbeFrames != 22500 || ref.BeyondPeak != m.BeyondPeak || m.Tail == nil || !reflect.DeepEqual(ref.Tail, m.Tail) {
				t.Fatal(tc, err, ref.Left, m.Left, ref.Tail, m.Tail)
			}
		}
		verify(measurePlans(t, plans, opts), evaluationRiff())
		args := maps.Clone(opts)
		args["plans"], args["mode"], args["selection_id"] = plans, "settings", id
		data, _ := json.Marshal(args)
		verify(ExecuteDI(t.Context(), "di_evaluate", data), dry)
	}
	for _, bad := range []any{-1, 0, 3, 8, 2.5, true, "auto", nil} {
		if r := measurePlans(t, plans, map[string]any{"nam_factor": bad}); r.Code != "invalid_request" {
			t.Fatal(bad, r.Code)
		}
	}
}
