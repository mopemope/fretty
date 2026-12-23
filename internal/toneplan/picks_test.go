package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
)

func TestCompareAcrossBatches(t *testing.T) {
	dir, c, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	stage := func(field string, delta int) string {
		t.Helper()
		r := Refine(c, Refinement{Base: &base, Field: field, Deltas: []int{delta}})
		s := Evaluate(c, r.Plans, true)
		if s.Code != "ok" || s.Batch == "" {
			t.Fatal(s)
		}
		return s.Batch
	}
	a, b := stage("treble_db", -2), stage("middle_db", 2)
	data := fmt.Appendf(nil, `{"picks":[{"batch":%q,"stage_slot":2},{"batch":%q,"stage_slot":2}],"focus":"palm"}`, a, b)
	r := Execute(t.Context(), "compare", data)
	if r.Code != "ok" || r.Count != 2 || len(r.Measurements) != 2 || r.Batch != "" {
		t.Fatal(r)
	}
	if r.Measurements[0].Settings.Treble != -2 || r.Measurements[1].Settings.Middle != 2 {
		t.Fatal(r.Measurements)
	}
	// Compare the exact same renders against a normal evaluation. Only
	// summaries, section selection and trim advice may differ.
	plan, err := json.Marshal(r.PlanResult)
	if err != nil {
		t.Fatal(err)
	}
	again := Execute(t.Context(), "evaluate", plan)
	if again.Code != "ok" || again.Count != 2 {
		t.Fatal(again)
	}
	for i, m := range r.Measurements {
		full := again.Measurements[i]
		if m.Left != full.Left || m.Right != full.Right || !reflect.DeepEqual(m.Relative, full.Relative) ||
			len(m.Sections) != 1 || m.Sections[0].Name != "palm" || m.Sections[0].RMS != full.Sections[2].RMS ||
			m.LUFS == nil || m.LoudnessTrim == nil || *m.LoudnessTrim > 0 || m.Trim != nil ||
			m.TruePeak*math.Pow(10, *m.LoudnessTrim/20) > 1+1e-12 {
			t.Fatal(i, m)
		}
	}
	one, two := r.Measurements[0], r.Measurements[1]
	x, y := one.Sections[0], two.Sections[0]
	// Only roundoff in the LU subtraction and the dB ratio identity is expected.
	const tol = 1e-12
	if math.Abs((*one.LUFS+*one.LoudnessTrim)-(*two.LUFS+*two.LoudnessTrim)) > tol ||
		x.Relative != nil || y.Relative == nil || y.Relative.Reference != 1 || y.Relative.Low == nil ||
		math.Abs(*y.Relative.Low-20*math.Log10((y.Bands[0]/y.RMS)/(x.Bands[0]/x.RMS))) > tol {
		t.Fatal(one, two)
	}
	t.Logf("palm low balance %+.3f dB, full phrase %+.3f dB", *y.Relative.Low, *two.Relative.Low)
	r.Stage()
	if batches, err := readBatches(false); err != nil || len(batches) != 2 || r.Batch != "" {
		t.Fatal("published compare wrapper", r.Batch, err)
	}
	again.Stage()
	if again.Batch == "" || again.Measurements[1].Slot != 2 {
		t.Fatal(again)
	}
}

func TestCompareMixedPicks(t *testing.T) {
	dir, c, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	metal := comparison(base, "metal")[0]
	metal.Steps = []Adjustment{{"gate_threshold_db", -2}, {"warmer", 2}}
	id, err := store([]PlanSpec{metal})
	if err != nil {
		t.Fatal(err)
	}
	bright := base
	bright.Version = 2
	bright.Steps = []Adjustment{{"brighter", 1}}
	encode := func(v PlanSpec) []byte {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	data := fmt.Appendf(nil, `{"picks":[{"base":%s},{"batch":%q,"stage_slot":1},{"base":%s}]}`, encode(bright), id, encode(base))
	r := Execute(t.Context(), "compare", data)
	if r.Code != "ok" || len(r.Measurements) != 3 || r.PlanResult == nil || len(r.PlanResult.Plans) != 3 {
		t.Fatal(r)
	}
	for i, original := range []PlanSpec{bright, metal, base} {
		p := r.PlanResult.Plans[i]
		m := r.Measurements[i]
		if p.Version != 3 || len(p.Steps) != 0 || p.Style != "" || p.Variant != "" || !p.sameAssets(original) ||
			len(m.Sections) != 0 || i > 0 && (m.Relative == nil || m.Relative.Reference != 1) {
			t.Fatal(p, m)
		}
		before, err := Resolve(c, original, config.Preset{})
		if err != nil {
			t.Fatal(err)
		}
		after, err := Resolve(c, p, config.Preset{})
		if err != nil || !reflect.DeepEqual(before.Rig, after.Rig) {
			t.Fatal(err, before.Rig, after.Rig)
		}
	}
	// Independent edits cannot be spliced into an ordinary refinement set.
	if bad := Evaluate(c, []PlanSpec{bright, metal, base}, false); bad.Code != "invalid_request" {
		t.Fatal(bad)
	}
}

func TestCompareRejectsInvalidPicks(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	check := func(data []byte, code string) {
		t.Helper()
		r := Execute(t.Context(), "compare", data)
		if r.Code != code || r.Count != 0 || len(r.Measurements) != 0 || r.PlanResult != nil || r.Batch != "" {
			t.Fatal(string(data), code, r)
		}
	}
	const staged = `{"batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","stage_slot":1}`
	for _, bad := range []string{
		`{}`, `{"picks":[]}`, `{"picks":[{}]}`, `{"picks":[{},{}]}`,
		`{"picks":[` + staged + `,` + staged + `,` + staged + `,` + staged + `]}`,
		`{"picks":[` + staged + `,{"base":{},"stage_slot":1}]}`,
		`{"picks":[` + staged + `,{"base":{},"batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","stage_slot":2}]}`,
		`{"picks":[` + staged + `,{"batch":"../private_key","stage_slot":1}]}`,
		`{"picks":[` + staged + `,{"batch":"ABCDEFGHIJKLMNOPQRSTUVWXYZ","stage_slot":4}]}`,
		`{"picks":[` + staged + `,` + staged + `],"focus":"secret"}`,
		`{"picks":[` + staged + `,` + staged + `],"focus":null}`,
	} {
		check([]byte(bad), "invalid_request")
	}
	check([]byte(`{"picks":[`+staged+`,`+staged+`]}`), "base_unavailable")
	badFocus := []byte(`{"picks":[` + staged + `,` + staged + `],"focus":"secret"}`)
	if r := Execute(t.Context(), "compare", badFocus); r.Code != "invalid_request" ||
		!strings.Contains(strings.Join(r.Hints, " "), "palm") || strings.Contains(strings.Join(r.Hints, " "), "secret") {
		t.Fatal(r)
	}
	for _, tc := range []struct {
		edit func(*PlanSpec)
		code string
	}{
		{func(p *PlanSpec) { p.Amp.ID = "another" }, "different_assets"},
		{func(p *PlanSpec) { p.Amp.SHA = "different" }, "different_assets"},
		{func(p *PlanSpec) { p.Amp.Role = "amp_head" }, "different_assets"},
		{func(p *PlanSpec) { p.Cab = &Ref{Role: "cab"} }, "different_assets"},
		{func(p *PlanSpec) { p.Reason = "do something" }, "invalid_request"},
		{func(p *PlanSpec) { p.Warnings = []string{"user text"} }, "invalid_request"},
		{func(p *PlanSpec) { p.Version = 2; p.Steps = []Adjustment{{"bass_db", 2}, {"bass_db", -2}} }, "duplicate_settings"},
		{func(p *PlanSpec) { p.Version = 2; p.Bass = 15; p.Steps = []Adjustment{{"fuller", 2}, {"tighter", 2}} }, "adjustment_out_of_range"},
	} {
		p := base
		tc.edit(&p)
		a, err := json.Marshal([]map[string]PlanSpec{{"base": base}, {"base": p}})
		if err != nil {
			t.Fatal(err)
		}
		check(fmt.Appendf(nil, `{"picks":%s}`, a), tc.code)
	}
}

func TestComparisonMissingLevels(t *testing.T) {
	for _, code := range []string{"ok", "silent", "prepare_failed"} {
		row := Measurement{Code: code, Sections: []Section{{Name: "soft"}}}
		other := Measurement{Code: "ok", LUFS: new(-20.), Sections: []Section{{Name: "soft", RMS: 1}}}
		r := Result{Version: 1, Count: 2, Code: "ok", Measurements: []Measurement{row, other}}
		r.compactComparison(new("soft"))
		if r.Measurements[1].LoudnessTrim != nil || r.Measurements[1].Sections[0].Relative != nil {
			t.Fatal(r)
		}
		if code == "ok" {
			if r.Code != "ok" || r.PlanResult == nil {
				t.Fatal(r)
			}
		} else if r.Code != "comparison_unavailable" || r.PlanResult != nil {
			t.Fatal(r)
		}
	}
}
