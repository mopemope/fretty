package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/recording"
)

func TestLockedAdjustments(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	base.Version = 4
	base.Gain = -1
	base.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 385, Mix: .16, Feedback: .26, KeepDry: true}}}
	raw, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	call := func(op, fields string) Result {
		t.Helper()
		return Execute(t.Context(), op, fmt.Appendf(nil, `{"base":%s,%s}`, raw, fields))
	}
	for _, tc := range []struct{ op, fields, lock string }{
		{"feedback", `"issues":["harsh","too_much_delay"]`, "delay"},
		{"feedback", `"issues":["too_clean"]`, "amp_gain_db"},
		{"shape", `"goal":"tighter"`, "middle_db"},
		{"refine", `"field":"treble_db","deltas_db":[-1]`, "treble_db"},
		{"fx", `"variants":[{}]`, "delay"},
		{"fx", `"target":{"style":"lead","effects":["delay"]}`, "delay"},
		{"fx", `"target":{"style":"lead","effects":["room"]}`, "room"},
	} {
		r := call(tc.op, tc.fields+fmt.Sprintf(`,"locked":[%q]`, tc.lock))
		if r.Code != "locked_control" || r.Count != 0 || r.PlanResult != nil || len(r.Plans) != 0 || !strings.Contains(strings.Join(r.Hints, " "), tc.lock) {
			t.Fatal(tc, r)
		}
	}
	if r := call("refine", `"locked":["delay"],"field":"delay.mix","deltas_db":[1]`); r.Code != "invalid_request" {
		t.Fatal(r)
	}
	for _, bad := range []string{`["delay","delay"]`, `["made_up"]`, `[null]`, `"delay"`, `null`} {
		if r := call("feedback", `"issues":["harsh"],"locked":`+bad); r.Code != "invalid_request" {
			t.Fatal(bad, r)
		}
	}
	fx := call("fx", `"target":{"style":"lead","effects":["delay","chorus"]},"locked":["delay"]`)
	if fx.Code != "ok" || fx.Count != 3 || len(fx.Plans) != 3 {
		t.Fatal(fx)
	}
	for i, p := range fx.Plans {
		if p.FX == nil || p.FX.Delay != base.FX.Delay || p.FX.Chorus.Enabled != (i > 0) {
			t.Fatal(i, p)
		}
	}
	current := dsp.Edit{FX: base.FX.FX}
	current.Blocks[0].InDB = base.Gain
	id, err := ShareEdit(base, current, current)
	if err != nil {
		t.Fatal(err)
	}
	r := Execute(t.Context(), "feedback", fmt.Appendf(nil, `{"edit_id":%q,"issues":["harsh"],"locked":["amp_gain_db","delay"]}`, id))
	if r.Code != "ok" || r.PlanResult == nil || r.Count != 3 || len(r.PlanResult.Plans) != 3 {
		t.Fatal(r)
	}
	for i, p := range r.PlanResult.Plans {
		if p.Gain != base.Gain || p.FX == nil || p.FX.Delay != base.FX.Delay || p.Treble != -i {
			t.Fatal(i, p)
		}
	}
	batch, err := store([]PlanSpec{base})
	if err != nil {
		t.Fatal(err)
	}
	if b := Execute(t.Context(), "feedback", fmt.Appendf(nil, `{"batch":%q,"stage_slot":1,"issues":["too_much_delay"],"locked":["delay"]}`, batch)); b.Code != "locked_control" {
		t.Fatal(b)
	}
	if r := call("feedback", `"issues":["too_much_delay"]`); r.Code != "ok" || r.Count < 2 {
		t.Fatal(r)
	}
}

func TestLockedMatch(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	base.Version = 3
	target := base
	target.Bass = 3
	for _, locked := range []Locks{{"amp_gain_db", "middle_db", "treble_db"}, {"amp_gain_db", "middle_db", "treble_db", "bass_db"}} {
		req, err := json.Marshal(matchRequest{Base: base, Target: target, Locked: matchLocks(locked)})
		if err != nil {
			t.Fatal(err)
		}
		r := Execute(t.Context(), "match", req)
		if r.Code != "ok" || r.Match == nil || r.PlanResult == nil || len(r.PlanResult.Plans) != r.Count {
			t.Fatal(r)
		}
		if len(locked) == 4 {
			if r.Match.Renders != 2 || r.Count != 1 {
				t.Fatal(r.Match, r.Count)
			}
		} else if r.Count != 2 || r.Match.Renders > 6 || r.PlanResult.Plans[1].Bass != 3 {
			t.Fatal(r.Match, r.Count)
		}
	}
}

func TestLockedDIAndReference(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	dry := referenceFile(t, evaluationRiff()[:48000])
	if err := recording.SelectDI(dry); err != nil {
		t.Fatal(err)
	}
	id, _, err := recording.SelectedDI("")
	if err != nil {
		t.Fatal(err)
	}
	target := base
	target.Bass = 3
	all := Locks{"bass_db", "middle_db", "treble_db", "amp_gain_db"}
	req, _ := json.Marshal(map[string]any{"locked": all, "base": base, "selection_id": id, "target": target})
	di := ExecuteDI(t.Context(), "di_match", req)
	if di.Code != "ok" || di.DI == nil || di.Match == nil || di.Match.Renders != 2 || di.Count != 1 {
		t.Fatal(di)
	}
	ref, err := LoadReference(dry, dry)
	if err != nil {
		t.Fatal(err)
	}
	req, _ = json.Marshal(map[string]any{"locked": all, "base": base})
	wav := ref.Match(t.Context(), req)
	if wav.Code != "ok" || wav.Match == nil || wav.Match.Renders != 1 || wav.Count != 1 {
		t.Fatal(wav)
	}
}
