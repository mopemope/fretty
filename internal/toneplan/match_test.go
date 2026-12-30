package toneplan

import (
	"encoding/json/v2"
	"maps"
	"math"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/recording"
)

func TestMatch(t *testing.T) {
	_, c, base := fixture(t)
	base.Version = 3
	base.GateDB = -90
	target := base
	target.Bass = 3
	run := func(p PlanSpec, dry []float32) Result {
		return (matchRequest{Base: base, Target: p}).search(t.Context(), &Resolver{Catalog: c}, dry, diWindows{}, Result{Version: 1, Code: "ok"})
	}
	r := run(target, evaluationRiff())
	if r.Code != "ok" || r.Match == nil || r.Count != 2 || r.PlanResult == nil {
		t.Fatal(r)
	}
	m := r.Match
	t.Logf("before %+v after %+v", m.Before, m.After)
	if m.Before.Distance <= 0 || m.After.Distance != 0 || m.Renders > 18 {
		t.Fatal(m)
	}
	plans := r.PlanResult.Plans
	if len(plans) != 2 || plans[0].Bass != 0 || plans[1].Bass != 3 || plans[1].GateDB != -90 || !plans[1].sameAssets(base) || !validComparison(plans) {
		t.Fatal(plans)
	}
	drive := base
	drive.Gain = 3
	fit := run(drive, evaluationRiff())
	if fit.Count != 2 || fit.Match.After.Distance >= fit.Match.Before.Distance || fit.PlanResult.Plans[1].Gain <= 0 {
		t.Fatalf("gain match %+v %+v", fit.Match, fit.PlanResult)
	}
	same := run(base, evaluationRiff())
	if same.Count != 1 || same.Match.Renders != 2 || same.Match.After.Distance != 0 {
		t.Fatal(same)
	}
	if silent := run(target, make([]float32, 4800)); silent.Code != "no_comparable_audio" || silent.PlanResult != nil {
		t.Fatal(silent)
	}
	conflict := target
	conflict.Amp.Role = "amp_head"
	conflict.Cab = &Ref{Role: "cab"}
	if bad := run(conflict, evaluationRiff()); bad.Code != Unknown.Error() || bad.PlanResult != nil {
		t.Fatal(bad)
	}
	conflict.Amp.ID = downloadPrefix + conflict.Amp.ID
	if bad := run(conflict, evaluationRiff()); bad.Code != Invalid.Error() {
		t.Fatal(bad)
	}
	target.Amp.SHA = "stale"
	if bad := run(target, evaluationRiff()); bad.Code == "ok" || bad.PlanResult != nil {
		t.Fatal(bad)
	}
}

func TestMatchIgnoresLevel(t *testing.T) {
	// Binary scaling preserves each sample ratio exactly. Only float64 log rounding remains.
	x := evaluationRiff()
	y := make([]float32, len(x))
	for i, v := range x {
		y[i] = v / 2
	}
	a, b := matchSignal{}, matchSignal{}
	a.m, a.bands = measureTake(stereo{x, x}, diWindows{})
	b.m, b.bands = measureTake(stereo{y, y}, diWindows{})
	d, ok := a.delta(b)
	if !ok || d.Distance > 1e-10 || math.Abs(d.RMS-20*math.Log10(2)) > 1e-10 {
		t.Fatal(d)
	}
	unsafe := a
	unsafe.m.Tail = &Tail{FullPeak: 1}
	if _, ok := unsafe.delta(b); ok {
		t.Error("accepted clipped tail")
	}
	unsafe = a
	unsafe.m.TruePeak = 1
	if _, ok := unsafe.delta(b); ok {
		t.Error("accepted intersample overload")
	}
	unsafe = a
	unsafe.m.WindowLost = true
	if _, ok := b.delta(unsafe); ok {
		t.Error("accepted lost windows")
	}
	unsafe = a
	unsafe.m.Code = "clipped"
	if _, ok := unsafe.delta(b); ok {
		t.Error("accepted clipped audio")
	}
}

func TestMatchRender(t *testing.T) {
	c, base := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	base.Version = 4
	base.FX = &Effects{FX: dsp.FX{
		Drive: dsp.Drive{Enabled: true, GainDB: 6, ToneHz: 5500, LevelDB: -6, Mix: 45},
		Delay: dsp.Delay{Enabled: true, TimeMS: 375, Sync: "1/8.", Mix: .35, Feedback: .3},
	}}
	target := base
	target.Bass = 3
	req := map[string]any{"auto_nam": true, "nam_factor": 2.0, "drive_2x": true, "amp_knob_db": 3.0, "amp_level_trim": true, "bpm": 96.0, "tail_ms": 500.0}
	effective := maps.Clone(req)
	effective["amp_level_trim_db"] = -1.5
	args := maps.Clone(req)
	args["base"], args["target"] = base, target
	args["locked"] = Locks{"amp_gain_db", "middle_db", "treble_db"}
	verify := func(r Result, wav bool) {
		t.Helper()
		if r.Code != "ok" || r.Match == nil || r.Match.Before.Distance <= 0 || r.Match.After.Distance != 0 || r.PlanResult == nil || r.PlanResult.Count != 2 || r.PlanResult.Plans[1].Bass != 3 {
			t.Fatal(r.Code, r.Match)
		}
		checkRender(t, r, req, effective)
		raw, _ := json.Marshal(r.Match)
		// Only the render objects are needed here.
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"before_render", "after_render", "target_render"} {
			m, ok := fields[key].(map[string]any)
			if wav && key == "target_render" {
				if ok {
					t.Fatal("processed recorded target")
				}
				continue
			}
			if !ok || m["auto_nam_db"] != -4.0 || m["oversample_delay_frames"] != 96.0 || m["delay_frames"] != 22500.0 || m["tail"] == nil {
				t.Fatal(key, m)
			}
		}
	}
	raw, _ := json.Marshal(args)
	verify(Execute(t.Context(), "match", raw), false)
	id := selectFeedbackDI(t, steppedDI())
	args["selection_id"] = id
	raw, _ = json.Marshal(args)
	verify(ExecuteDI(t.Context(), "di_match", raw), false)

	_, dry, err := recording.SelectedDI(id)
	if err != nil {
		t.Fatal(err)
	}
	p, err := Resolve(c, target, config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	p.Rig.Drive2x = true
	p.Rig.Blocks[0].AmpGain = dsp.AmpGain{DB: 3, Compensate: true}
	ref, err := RenderRig(t.Context(), p, dry, new(0.0), 2, 96, 0)
	if err != nil {
		t.Fatal(err)
	}
	delete(args, "target")
	delete(args, "selection_id")
	raw, _ = json.Marshal(args)
	verify(MatchFiles(t.Context(), referenceFile(t, ref.Audio[0]), referenceFile(t, dry), raw), true)
}

func TestMatchAutoTrimChange(t *testing.T) {
	_, base := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	target := base
	target.Gain = 3
	data, _ := json.Marshal(map[string]any{"base": base, "target": target, "locked": Locks{"bass_db", "middle_db", "treble_db"}, "auto_nam": true})
	r := Execute(t.Context(), "match", data)
	if r.Code != "ok" || r.Match == nil || r.Match.After.Distance != 0 || r.Count != 2 || r.PlanResult.Plans[1].Gain != 3 {
		t.Fatal(r.Code, r.Match)
	}
	m := r.Match
	if m.BeforeRender.InputTrim != "Auto -4.00 dB" || m.TargetRender.InputTrim != "Manual +3 dB" || m.AfterRender.InputTrim != m.TargetRender.InputTrim {
		t.Fatal(m)
	}
}

func TestMatchRenderInvalid(t *testing.T) {
	data := []byte(`{"base":{"version":1},"target":{"version":1},"nam_factor":3}`)
	if r := Execute(t.Context(), "match", data); r.Code != "invalid_request" {
		t.Fatal(r.Code)
	}
	if r := ExecuteDI(t.Context(), "di_match", []byte(`{"base":{"version":1},"target":{"version":1},"selection_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","bpm":0}`)); r.Code != "invalid_request" {
		t.Fatal(r.Code)
	}
	if r := MatchFiles(t.Context(), "missing", "", []byte(`{"base":{"version":1},"tail_ms":5001}`)); r.Code != "invalid_request" {
		t.Fatal(r.Code)
	}
}
