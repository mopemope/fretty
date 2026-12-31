package toneplan

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTargetFXRoundTrip(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	call := func(op string, req any) Result {
		t.Helper()
		data, err := json.Marshal(req)
		if err != nil {
			t.Fatal(err)
		}
		return Execute(t.Context(), op, data)
	}
	r := call("target", Target{Artist: "Example Band", Song: "Sky Clock", Section: "solo", Style: "lead", Effects: []string{"delay", "chorus"}})
	b, _ := json.Marshal(r)
	if r.FXSuggestion == nil || !strings.Contains(string(b), `"fx_suggestion"`) {
		t.Fatalf("no FX preview: %s", b)
	}
	base.Version, base.Middle, base.GateDB = 3, 2, -54
	plans := call("fx", map[string]any{"base": base, "target": r.Target})
	if plans.Code != "ok" || len(plans.Plans) != 3 || plans.Plans[0].FX != nil {
		t.Fatal(plans)
	}
	a, bold := plans.Plans[1].effects(), plans.Plans[2].effects()
	if a.FX != r.FXSuggestion.Subtle.FX || bold.FX != r.FXSuggestion.Stronger.FX {
		t.Fatal("preview differs from plan")
	}
	if !a.Delay.Enabled || !a.Chorus.Enabled || a.Compressor.Enabled || bold.Delay.Mix <= a.Delay.Mix || bold.Chorus.Mix <= a.Chorus.Mix {
		t.Fatal(a, bold)
	}
	for _, v := range plans.Plans {
		if v.Amp != base.Amp || v.Middle != 2 || v.GateDB != -54 {
			t.Fatal(v)
		}
	}
	evaluated := call("evaluate", plans)
	if len(evaluated.Measurements) != 3 || evaluated.Batch != "" || LatestBatchID() != "" {
		t.Fatal(evaluated)
	}
	for i, m := range evaluated.Measurements {
		if m.Code != "ok" || m.Settings.FX != plans.Plans[i].effects() || i > 0 && m.Left == evaluated.Measurements[i-1].Left {
			t.Fatalf("measurement %d: %+v", i, m)
		}
	}
}

func TestTargetFXRules(t *testing.T) {
	preview := func(x Target) *FXSuggestion {
		t.Helper()
		data, err := json.Marshal(x)
		if err != nil {
			t.Fatal(err)
		}
		r := Execute(t.Context(), "target", data)
		if r.Target == nil || r.Code != "ok" || r.FXSuggestion == nil && len(r.Hints) == 0 {
			t.Fatal(x, r)
		}
		return r.FXSuggestion
	}
	lead := preview(Target{Style: "lead"})
	if lead == nil || lead.Subtle.Delay.TimeMS != 380 || lead.Subtle.Delay.Mix != .08 || lead.Stronger.Delay.Mix != .15 {
		t.Fatal(lead)
	}
	if other := preview(Target{Style: "lead", Artist: "Fiction", Song: "Anything", Section: "clean"}); other == nil || *other != *lead {
		t.Fatal("labels affected suggestion", other)
	}
	if s := preview(Target{Style: "lead", Sustain: "short", Gain: "clean", Effects: []string{"ディレイ"}}); s == nil || s.Subtle.Delay.TimeMS != 95 || s.Subtle.Delay.Mix != .10 {
		t.Fatal(s)
	}
	if s := preview(Target{Style: "lead", Effects: []string{"コーラス"}, Treble: "smooth"}); s == nil || s.Subtle.Delay.Enabled || s.Subtle.Chorus.Rate != .5 {
		t.Fatal(s)
	}
	if s := preview(Target{Style: "funk"}); s == nil || s.Subtle.Compressor.Attack != 28 || s.Subtle.Compressor.Ratio >= s.Stronger.Compressor.Ratio {
		t.Fatal(s)
	}
	if s := preview(Target{Style: "rock", Dynamics: "compressed", Attack: "soft"}); s == nil || s.Subtle.Compressor.Attack != 4 || s.Subtle.Delay.Enabled {
		t.Fatal(s)
	}
	for _, labels := range [][]string{{"dry"}, {"none", "delay"}, {"room", "reverb"}, {"flanger"}, {"delay", "unknown"}} {
		if s := preview(Target{Style: "lead", Effects: labels}); s != nil {
			t.Fatal(labels, s)
		}
	}
	if s := preview(Target{Style: "rock", Effects: []string{"chorus"}}); s == nil || !s.Subtle.Chorus.Enabled || s.Subtle.Delay.Enabled || s.Subtle.Drive.Enabled || s.Subtle.Tremolo.Enabled {
		t.Fatal("explicit effect replaced by style", s)
	}
	if s := preview(Target{Style: "metal"}); s != nil {
		t.Fatal("unrequested effect for tight rhythm", s)
	}
	for _, style := range Styles() {
		for _, labels := range [][]string{nil, {"compressor", "chorus", "delay", "reverb"}} {
			s := preview(Target{Style: style, Effects: labels})
			if s == nil {
				if labels != nil {
					t.Fatal(style)
				}
				continue
			}
			if s.Stronger == s.Subtle || s.Stronger.Validate() != nil || s.Subtle.Validate() != nil || s.Reason == "" {
				t.Fatal(style, s)
			}
		}
	}
}

func TestTargetFXExistingAndHistory(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	base.Version = 4
	var f Effects
	if err := json.Unmarshal([]byte(exampleFX), &f); err != nil {
		t.Fatal(err)
	}
	base.FX = &f
	target := Target{Style: "clean", Effects: []string{"compressor"}}
	data, _ := json.Marshal(map[string]any{"base": base, "target": target})
	r := Execute(t.Context(), "fx", data)
	if r.Count != 3 || r.Plans[0].effects() != f {
		t.Fatal(r)
	}
	for _, p := range r.Plans {
		if p.FX.Delay != f.Delay || p.FX.Chorus != f.Chorus || p.FX.Drive != f.Drive || p.FX.Tremolo != f.Tremolo {
			t.Fatal("unrelated settings changed", p)
		}
	}
	b, _ := json.Marshal(r)
	ev := Execute(t.Context(), "evaluate", b)
	if ev.Count != 3 || ev.Measurements[1].Left == ev.Measurements[2].Left {
		t.Fatal(ev)
	}
	ev.Stage()
	if ev.Batch == "" {
		t.Fatal(ev)
	}
	// The first suggestion is already the selected sound. Keep it once.
	data, _ = json.Marshal(map[string]any{"batch": ev.Batch, "stage_slot": 2, "target": target})
	next := Execute(t.Context(), "fx", data)
	if next.Count != 2 || next.Plans[0].effects() != r.Plans[1].effects() || next.Plans[1].effects() != r.Plans[2].effects() || next.Batch != "" {
		t.Fatal(next)
	}
}

func TestTargetFXRoomAndValidation(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	path := filepath.Join(dir, "space.wav")
	if err := os.WriteFile(path, testCab, 0600); err != nil {
		t.Fatal(err)
	}
	search := Execute(t.Context(), "search", []byte(`{"kind":"ir"}`))
	if search.Count != 1 {
		t.Fatal(search)
	}
	room := search.Assets[0].Ref
	room.Role = "reverb"
	target := Target{Style: "lead", Effects: []string{"リバーブ", "delay"}}
	check := func(want string, args map[string]any) Result {
		t.Helper()
		args["base"] = base
		data, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		r := Execute(t.Context(), "fx", data)
		if r.Code != want || r.Code != "ok" && (len(r.Plans) != 0 || r.Batch != "") {
			t.Fatal(want, r)
		}
		return r
	}
	check("room_required", map[string]any{"target": target})
	check("no_fx_suggestion", map[string]any{"target": Target{Style: "lead", Effects: []string{"dry"}}})
	for _, args := range []map[string]any{
		{"target": target, "variants": []Effects{{}}},
		{"target": target, "variants": []Effects{}},
		{"target": target, "room": Ref{room.ID, room.SHA, "room"}},
		{"target": target, "room": Ref{room.ID, room.SHA, "cab"}},
		{"target": target, "room": Ref{"download:" + room.ID, room.SHA, "reverb"}},
		{"target": target, "room": map[string]string{"path": path}},
		{"variants": []Effects{{}}, "room": room},
		{"target": Target{Style: "clean"}, "room": room},
		{"target": Target{Style: "unknown"}},
	} {
		check("invalid_request", args)
	}
	r := check("ok", map[string]any{"target": target, "room": room})
	if r.Count != 3 || r.Plans[1].FX.Room.Mix != .09 || r.Plans[2].FX.Room.Mix != .17 || r.Plans[2].FX.Room.SHA != room.SHA || !r.Plans[1].FX.Delay.Enabled {
		t.Fatal(r)
	}
	b, _ := json.Marshal(r)
	if ev := Execute(t.Context(), "evaluate", b); ev.Code != "ok" || ev.Measurements[2].Settings.FX.Room.Role != "reverb" {
		t.Fatal(ev)
	}
	old := base
	base.Version = 4
	base.FX = &Effects{Room: RoomIR{ID: room.ID, SHA: room.SHA, Role: room.Role, Mix: .22}}
	for _, args := range []map[string]any{{"target": target, "locked": []string{"room"}}, {"target": target, "locked": []string{"room"}, "room": room}} {
		result := check("ok", args)
		if result.Count != 3 || len(result.Plans) != 3 {
			t.Fatal(result)
		}
		for i, p := range result.Plans {
			if p.FX == nil || p.FX.Room != base.FX.Room || p.FX.Delay.Enabled != (i > 0) {
				t.Fatal(i, p)
			}
		}
	}
	other := room
	other.ID = strings.Repeat("a", 64)
	check("locked_control", map[string]any{"target": target, "locked": []string{"room"}, "room": other})
	base = old
	base.Amp.Role = "amp_head"
	base.Cab = &Ref{room.ID, room.SHA, "cab"}
	check("invalid_request", map[string]any{"target": target, "room": room})
	base = old
	if err := os.WriteFile(path, []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	check(Changed.Error(), map[string]any{"target": target, "room": room})
}
