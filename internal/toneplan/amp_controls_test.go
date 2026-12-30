package toneplan

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestSavedAmpPlan(t *testing.T) {
	_, base := songFixture(t)
	req := map[string]any{"version": 5, "amp": base.Amp, "amp_controls": map[string]any{"gain_db": 3, "level_trim": true}}
	raw, err := json.Marshal(map[string]any{"plans": []any{req}})
	if err != nil {
		t.Fatal(err)
	}
	planned := Execute(t.Context(), "plan", raw)
	if planned.Code != "ok" || planned.Count != 1 {
		t.Fatal(planned.Code)
	}
	raw, _ = json.Marshal(planned)
	staged := Execute(t.Context(), "stage", raw)
	staged.Stage()
	if staged.Batch == "" || staged.Measurements[0].Settings.Controls.GainDB != 3 {
		t.Fatal(staged.Code)
	}
	saved := songCall(t, "save", map[string]any{"batch": staged.Batch, "stage_slot": 1, "song": "Control", "section": "Solo"})
	if saved.Count != 1 {
		t.Fatal(saved.Code)
	}
	loaded := songCall(t, "load", map[string]string{"revision": saved.Songs[0].Revision})
	if loaded.PlanResult == nil {
		t.Fatal(loaded.Code)
	}
	p := loaded.PlanResult.Plans[0]
	if p.Gain != 0 || p.Version != 5 || p.ampControls() != (AmpControls{GainDB: 3, LevelTrim: true}) {
		t.Fatal(p)
	}
	ref := measurePlans(t, []PlanSpec{base}, map[string]any{"amp_knob_db": 3, "amp_level_trim": true})
	// The same processor and block boundaries must give identical statistics.
	if ref.Measurements[0].Left != staged.Measurements[0].Left || ref.Measurements[0].TruePeak != staged.Measurements[0].TruePeak {
		t.Fatal("GAIN or trim changed on stage")
	}
	replay := measurePlans(t, []PlanSpec{p}, nil)
	if replay.Measurements[0].Left != ref.Measurements[0].Left {
		t.Fatal("song recall changed gain")
	}
	for _, opt := range []map[string]any{{"amp_knob_db": 0}, {"amp_level_trim": false}} {
		if r := measurePlans(t, []PlanSpec{p}, opt); r.Code != "invalid_request" {
			t.Fatal(r.Code)
		}
	}
}

func TestSavedAmpTrim(t *testing.T) {
	c, p := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	p.Version = 5
	p.Controls = &AmpControls{GainDB: 3, LevelTrim: true}
	r := measurePlans(t, []PlanSpec{p}, map[string]any{"auto_nam": true, "nam_factor": 2})
	if r.Code != "ok" || !r.EffectiveRender.PerPlanAmp || !r.StageCheck.Defaults.PerPlanAmp || r.AuditionCheck[1].Setting != "amp_controls" || *r.Measurements[0].NAMInputGainDB != -1 || *r.Measurements[0].AutoNAMDB != -4 {
		t.Fatal(r.Code)
	}
	args, _ := json.Marshal(map[string]any{"base": p, "issues": []string{"too_distorted"}, "auto_nam": true})
	conflict := Execute(t.Context(), "feedback", args)
	if conflict.Code != "gain_direction_conflict" || !strings.Contains(strings.Join(conflict.Hints, " "), "amp_controls.gain_db") {
		t.Fatal(conflict.Code, conflict.Hints)
	}
	v := Refine(c, Refinement{Base: &p, Field: "middle_db", Deltas: []int{1}})
	if v.Code != "ok" || v.Count != 2 || v.Plans[1].ampControls() != *p.Controls {
		t.Fatal(v.Code)
	}
	v.Plans[1].Controls.GainDB++
	if validComparison(v.Plans) || p.Controls.GainDB != 3 {
		t.Fatal("mutable or changed controls")
	}
	rig, err := Resolve(c, p, config.Preset{Rig: &dsp.Rig{Drive2x: true}})
	if err != nil || rig.Rig.Blocks[0].InDB != 0 || rig.Rig.Blocks[0].AmpGain != p.Controls.gain() || !rig.Rig.Drive2x {
		t.Fatal(err)
	}
	for _, version := range []int{1, 2, 3, 4} {
		p.Version = version
		if _, _, _, _, err := p.Settings(); err == nil {
			t.Fatal("accepted controls", version)
		}
	}
	p.Version = 5
	for _, bad := range []*AmpControls{nil, {}, {GainDB: -13}, {GainDB: 13}} {
		p.Controls = bad
		if _, _, _, _, err := p.Settings(); err == nil {
			t.Fatal("accepted", bad)
		}
	}
	for _, ok := range []AmpControls{{GainDB: -12}, {GainDB: 12}, {LevelTrim: true}} {
		p.Controls = &ok
		if _, _, _, _, err := p.Settings(); err != nil {
			t.Fatal(ok, err)
		}
	}
}

func TestSavedAmpTone(t *testing.T) {
	dir, c, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	request := func(pr, res int) Result {
		data, err := json.Marshal(map[string]any{"plans": []any{map[string]any{"version": 5, "amp": base.Amp, "amp_controls": map[string]int{"presence_db": pr, "resonance_db": res}}}})
		if err != nil {
			t.Fatal(err)
		}
		return Execute(t.Context(), "plan", data)
	}
	flat := measurePlans(t, []PlanSpec{base}, nil)
	for _, tone := range []dsp.AmpTone{{Presence: 3}, {Resonance: 3}, {Presence: -6, Resonance: 6}} {
		r := request(tone.Presence, tone.Resonance)
		if r.Code != "ok" || r.Count != 1 {
			t.Fatal(tone, r.Code)
		}
		raw, _ := json.Marshal(r)
		staged := Execute(t.Context(), "stage", raw)
		if staged.Code != "ok" {
			t.Fatal(staged.Code)
		}
		preset, err := Resolve(c, base, config.Preset{})
		if err != nil {
			t.Fatal(err)
		}
		preset.Rig.Blocks[0].AmpTone = tone
		want, err := RenderRig(t.Context(), preset, evaluationRiff(), nil, 1, 120, 0)
		if err != nil {
			t.Fatal(err)
		}
		got := staged.Measurements[0]
		if got.Left != want.Left || got.Right != want.Right || got.TruePeak != want.TruePeak || got.Left == flat.Measurements[0].Left {
			t.Fatal("direct Rig and plan disagree", tone, got.Left, want.Left)
		}
		t.Logf("Presence %+d Resonance %+d RMS %.6f true peak %.6f", tone.Presence, tone.Resonance, got.Left.RMS, got.TruePeak)
		// Isolate each queue so equal mtimes cannot reorder the batch under test.
		t.Setenv("XDG_CACHE_HOME", t.TempDir())
		staged.Stage()
		history := Execute(t.Context(), "history", []byte("{}"))
		if staged.Batch == "" || len(history.History) != 1 || history.History[0].Batch != staged.Batch || history.History[0].Slots[0].Settings.Controls != r.Plans[0].ampControls() {
			t.Fatal("history lost controls")
		}
	}
	for _, x := range []int{-7, 7} {
		if request(x, 0).Code != "invalid_request" || request(0, x).Code != "invalid_request" {
			t.Fatal(x)
		}
	}
}

func TestSavedAmpCombined(t *testing.T) {
	dir, c, p := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	controls := AmpControls{GainDB: -2, LevelTrim: true, Presence: 3, Resonance: -2}
	p.Version, p.Controls = 5, &controls
	p.FX = &Effects{FX: dsp.FX{Drive: dsp.Drive{Enabled: true, GainDB: 6, LevelDB: -6, Mix: 70, ToneHz: 5500}}}
	target := p
	target.Bass = 3
	fit := (matchRequest{Base: p, Target: target}).search(t.Context(), &Resolver{Catalog: c}, evaluationRiff(), diWindows{}, Result{Version: 1, Code: "ok"})
	if fit.Count != 2 || fit.PlanResult == nil || fit.Match.After.Distance != 0 {
		t.Fatal("match", fit.Code)
	}
	best := fit.PlanResult.Plans[1]
	if best.ampControls() != controls || best.effects() != p.effects() || best.Bass != 3 {
		t.Fatal("lost amp controls in match")
	}
	saved := songCall(t, "save", map[string]any{"song": "Both", "section": "Intro", "base": best})
	if saved.Count != 1 {
		t.Fatal(saved.Code)
	}
	loaded := songCall(t, "load", map[string]string{"revision": saved.Songs[0].Revision})
	if loaded.PlanResult == nil {
		t.Fatal(loaded.Code)
	}
	recalled := loaded.PlanResult.Plans[0]
	if recalled.ampControls() != controls || recalled.effects() != p.effects() {
		t.Fatal("lost controls on recall")
	}
	// Compare the same synthetic performance with a Rig configured directly,
	// including nonzero gain, both amp bands, a pedal and final EQ.
	plain := target
	plain.Version, plain.Controls = 4, nil
	want, err := Resolve(c, plain, config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	want.Rig.Blocks[0].AmpGain = dsp.AmpGain{DB: -2, Compensate: true}
	want.Rig.Blocks[0].AmpTone = dsp.AmpTone{Presence: 3, Resonance: -2}
	ref, err := RenderRig(t.Context(), want, evaluationRiff(), nil, 2, 120, 0)
	got := measurePlans(t, []PlanSpec{recalled}, map[string]any{"nam_factor": 2})
	if err != nil || got.Code != "ok" || got.Measurements[0].Left != ref.Left || got.Measurements[0].TruePeak != ref.TruePeak {
		t.Fatal("combined render", err, got.Code)
	}
}
