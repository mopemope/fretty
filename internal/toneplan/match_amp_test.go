package toneplan

import (
	"encoding/json/v2"
	"reflect"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestMatchAmp(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	id := selectFeedbackDI(t, steppedDI())
	fixed := []string{"amp_gain_db", "bass_db", "middle_db", "treble_db"}
	for _, tc := range []struct {
		field string
		value AmpControls
	}{
		{"gain_db", AmpControls{GainDB: 3}},
		{"presence_db", AmpControls{Presence: -3}},
		{"resonance_db", AmpControls{Resonance: 3}},
	} {
		target := base
		target.Version, target.Controls = 5, new(tc.value)
		locks := append([]string{}, fixed...)
		for _, axis := range []string{"gain_db", "presence_db", "resonance_db"} {
			if axis != tc.field {
				locks = append(locks, axis)
			}
		}
		for _, di := range []bool{false, true} {
			args := map[string]any{"base": base, "target": target, "locked": locks}
			run := func() Result {
				if di {
					args["selection_id"] = id
				}
				data, err := json.Marshal(args)
				if err != nil {
					t.Fatal(err)
				}
				if di {
					return ExecuteDI(t.Context(), "di_match", data)
				}
				return Execute(t.Context(), "match", data)
			}
			if r := run(); r.Count != 1 || r.Match.Renders != 2 || r.Match.FitAmp {
				t.Fatal("default search changed", r.Code)
			}
			args["fit_amp"] = true
			r := run()
			if r.Count != 2 || !r.Match.FitAmp || r.Match.After.Distance != 0 || r.Match.Renders > 6 || (r.DI != nil) != di {
				t.Fatal(tc.field, di, r.Code, r.Match)
			}
			if di && r.DI.Contrast == nil {
				t.Fatal("missing quiet and loud DI windows")
			}
			a, b := r.PlanResult.Plans[0], r.PlanResult.Plans[1]
			if a.Controls != nil || b.Version != 5 || b.ampControls() != tc.value || b.Gain != 0 || !validComparison(r.PlanResult.Plans) {
				t.Fatal(a, b)
			}
			if !di && tc.field == "gain_db" {
				if eval := measurePlans(t, r.PlanResult.Plans, nil); eval.Count != 2 || eval.Measurements[1].Settings.Controls != tc.value {
					t.Fatal("could not re-evaluate fit", eval.Code)
				}
				if bad := measurePlans(t, r.PlanResult.Plans, map[string]any{"fit_amp": true}); bad.Code != "invalid_request" {
					t.Fatal("accepted fit option on evaluation")
				}
			}
			args["locked"] = append(locks, tc.field)
			if frozen := run(); frozen.Count != 1 || frozen.Match.Renders != 2 {
				t.Fatal("ignored lock", tc.field)
			}
			args["target"] = base
			for key, value := range map[string]any{"amp_knob_db": 0, "amp_level_trim": false} {
				args[key] = value
				if x := run(); x.Code != "invalid_request" {
					t.Fatal(key, x.Code)
				}
				delete(args, key)
			}
		}
	}
}

func TestMatchAmpSnapshot(t *testing.T) {
	_, c, p := fixture(t)
	p.Version = 4
	p.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 385, Mix: .16, Feedback: .26, KeepDry: true}}}
	p.GateDB = -90
	v5 := p
	v5.Version, v5.Controls = 5, &AmpControls{Presence: 3}
	q := matchRequest{Base: v5, Target: p, FitAmp: true, Locked: matchLocks{"gain_db", "resonance_db", "amp_gain_db", "middle_db", "treble_db", "bass_db"}}
	run := func() Result {
		return q.search(t.Context(), &Resolver{Catalog: c}, evaluationRiff()[:24000], diWindows{}, Result{Version: 1, Code: "ok"})
	}
	r := run()
	if r.Count != 2 || r.Match.After.Distance != 0 || v5.Controls.Presence != 3 {
		t.Fatal(r.Code, r.Match)
	}
	a, b := r.PlanResult.Plans[0], r.PlanResult.Plans[1]
	if a.ampControls() != *v5.Controls || b.Version != 4 || b.Controls != nil || b.effects() != p.effects() || b.GateDB != p.GateDB {
		t.Fatal(a, b)
	}
	v5.Controls.LevelTrim = true
	q.Base = v5
	if r := run(); r.Count != 2 || r.PlanResult.Plans[1].ampControls() != (AmpControls{LevelTrim: true}) {
		t.Fatal("trim not preserved")
	}
}

func TestMatchAmpReplay(t *testing.T) {
	_, c, base := fixture(t)
	opts := RenderSettings{AutoNAM: new(true), NAMFactor: new(2), TailMS: new(50)}
	run := func(q matchRequest) Result {
		return q.search(t.Context(), &Resolver{Catalog: c}, evaluationRiff()[:24000], diWindows{}, Result{Version: 1, Code: "ok"})
	}
	for _, tc := range []struct {
		target ToneSettings
		refine bool
	}{
		{ToneSettings{Middle: 2, Controls: AmpControls{GainDB: -3, Presence: -3, Resonance: 3}}, false},
		{ToneSettings{Controls: AmpControls{GainDB: -3, Presence: -3, Resonance: 3}}, true},
	} {
		q := matchRequest{Base: base, Target: tc.target.snapshot(base), RenderSettings: opts}
		plain := run(q)
		q.FitAmp = true
		r := run(q)
		if plain.Code != "ok" || r.Count != 2 || r.Match.Renders > 30 || r.Match.After.Distance >= r.Match.Before.Distance {
			t.Fatal(r.Code, r.Match)
		}
		if tc.refine {
			if r.PlanResult.Plans[1].Controls == nil || r.Match.After.Distance >= plain.Match.After.Distance {
				t.Fatal("amp refinement missing", plain.Match, r.Match)
			}
		} else if !reflect.DeepEqual(r.PlanResult, plain.PlanResult) || !reflect.DeepEqual(r.Match.AfterRender, plain.Match.AfterRender) {
			t.Fatal("default fit or its render details changed")
		}
		q.Base = r.PlanResult.Plans[1]
		q.FitAmp = false
		q.Locked = matchLocks{"amp_gain_db", "bass_db", "middle_db", "treble_db"}
		replay := run(q)
		if replay.Count != 1 || replay.Match.Before != r.Match.After || replay.Match.Renders != 2 {
			t.Fatal("trial leaked across axes", r.Match, replay.Match)
		}
	}
}
