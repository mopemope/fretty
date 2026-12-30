package toneplan

import (
	"encoding/json/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"strings"
	"testing"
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
