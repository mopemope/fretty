package toneplan

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json/v2"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Two PCM16 taps. Equal signs smooth the high end, opposite signs
// emphasize it. A stereo copy can invert the right side independently.
func pairIR(second int16, stereo bool) []byte {
	b := bytes.Clone(testCab[:44])
	if stereo {
		b[22], b[32] = 2, 4
		binary.LittleEndian.PutUint32(b[28:], 48000*4)
	}
	for _, x := range []int16{12000, second} {
		b = binary.LittleEndian.AppendUint16(b, uint16(x))
		if stereo {
			b = binary.LittleEndian.AppendUint16(b, uint16(-x))
		}
	}
	b[4], b[40] = byte(len(b)-8), byte(len(b)-44)
	return b
}

func pairAssets(t *testing.T) (string, []Ref, []Ref) {
	t.Helper()
	dir := mixedFolder(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	raw, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	for name, data := range map[string][]byte{
		"first.nam": raw, "second.nam": append(bytes.Clone(raw), ' '),
		"soft.wav": pairIR(12000, false), "edge.wav": pairIR(-12000, true),
	} {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	ref := func(query, role string) Ref {
		b, _ := json.Marshal(Query{Query: query})
		r := Execute(t.Context(), "search", b)
		if r.Count != 1 {
			t.Fatal(query, r)
		}
		a := r.Assets[0].Ref
		a.Role = role
		return a
	}
	return dir, []Ref{ref("first", "amp_head"), ref("second", "amp_head")}, []Ref{ref("soft", "cab"), ref("edge", "cab")}
}

func pairRequest(t *testing.T, heads, cabs []Ref, treble string) Result {
	t.Helper()
	data, err := json.Marshal(map[string]any{"target": Target{Style: "bright", Treble: treble}, "heads": heads, "cabs": cabs})
	if err != nil {
		t.Fatal(err)
	}
	return Execute(t.Context(), "recommend", data)
}

func TestRecommendCabPairs(t *testing.T) {
	dir, heads, cabs := pairAssets(t)
	for i, trait := range []string{"smooth", "bright"} {
		r := pairRequest(t, heads, cabs, trait)
		v := r.Recommendation
		if r.Code != "ok" || v == nil || v.Total != 4 || v.Examined != 4 || r.Count != 3 || !r.HasMore || r.Batch != "" {
			t.Fatal(r, v)
		}
		if v.Matches[0].Asset.ID != heads[0].ID || v.Matches[1].Asset.ID != heads[1].ID || v.Matches[0].Score <= v.Matches[2].Score {
			t.Fatal(v)
		}
		b, err := json.Marshal(r)
		if err != nil || strings.Contains(string(b), dir) {
			t.Fatal("invalid or unsafe response", err)
		}
		top := v.Matches[0]
		if top.Cab == nil || top.Cab.Ref != cabs[i] || top.Guide == nil || top.Guide.Style != "bright" || top.Guide.Target == nil || top.Guide.Target.Treble != trait {
			t.Fatal(top)
		}
		guide, _ := json.Marshal(top.Guide)
		g := Execute(t.Context(), "guide", guide)
		if g.PlanResult == nil || len(g.Measurements) != 3 || g.Measurements[1].TargetCheck == nil || len(g.PlanResult.Plans) == 0 || g.PlanResult.Plans[0].Amp != heads[0] || g.PlanResult.Plans[0].Cab == nil || *g.PlanResult.Plans[0].Cab != cabs[i] {
			t.Fatal(g)
		}
		input, _ := json.Marshal(g.PlanResult)
		if a := Execute(t.Context(), "evaluate", input); a.Code != "ok" || a.Batch != "" {
			t.Fatal(a)
		}
		t.Logf("%s top %s, high %.2f vs %.2f dB", trait, top.Cab.Name, v.Matches[0].Features.High, v.Matches[2].Features.High)
	}
}

func TestRecommendCabValidation(t *testing.T) {
	_, heads, cabs := pairAssets(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	raw, _ := json.Marshal(recommendRequest{Target: Target{Style: "bright"}, Heads: heads, Cabs: cabs})
	if r := Execute(ctx, "recommend", raw); r.Code != cancelled.Error() || r.Recommendation != nil {
		t.Fatal(r)
	}
	for _, tc := range []struct{ heads, cabs []Ref }{
		{heads, nil}, {nil, cabs}, {heads, []Ref{}}, {[]Ref{}, cabs},
		{append(heads, heads[0]), cabs}, {heads, append(cabs, cabs[0])},
		{heads, append(cabs, cabs[0], cabs[1], cabs[0])},
		{[]Ref{{heads[0].ID, heads[0].SHA, "amp_cab"}}, cabs},
		{[]Ref{{"download:" + heads[0].ID, heads[0].SHA, "amp_head"}}, cabs},
		{heads, []Ref{{cabs[0].ID, cabs[0].SHA, "room"}}},
		{heads, []Ref{{cabs[0].ID, cabs[0].SHA, "要確認"}}},
		{heads, []Ref{{"/tmp/cab.wav", cabs[0].SHA, "cab"}}},
	} {
		if r := pairRequest(t, tc.heads, tc.cabs, "bright"); r.Code != "invalid_request" || r.Recommendation != nil {
			t.Fatal(tc, r)
		}
	}
	for _, s := range []string{`"require_mono":true`, `"require_mono":false`, `"heads":[]`, `"heads":null,"cabs":null`, `"cabs":[]`, `"heads":[],"cabs":[]`} {
		if r := Execute(t.Context(), "recommend", []byte(`{"target":{"style":"rock"},`+s+`}`)); r.Code != "invalid_request" {
			t.Fatal(s, r)
		}
	}
}

func TestRecommendCabFailures(t *testing.T) {
	dir, heads, cabs := pairAssets(t)
	// The first head is a full rig according to a verified receipt, and
	// the second IR changed after selection. Only the other pair is usable.
	receipt := `{"author":"Tester","source":"https://www.tone3000.com/tones/test","license":"Test only","sha256":"` + heads[0].SHA + `","role":"amp_cab"}`
	if err := os.WriteFile(filepath.Join(dir, "first.nam.credit"), []byte(receipt), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "edge.wav"), testCab, 0600); err != nil {
		t.Fatal(err)
	}
	r := pairRequest(t, heads, cabs, "bright")
	v := r.Recommendation
	if r.Count != 1 || v == nil || v.Skipped != 3 || len(v.Rejected) != 3 || v.Rejected[0] != (RejectedPair{1, 1, Unknown.Error()}) || v.Rejected[2] != (RejectedPair{2, 2, Changed.Error()}) || r.HasMore {
		t.Fatal(r, v)
	}
	if m := v.Matches[0]; m.Asset.Ref != heads[1] || m.Cab.Ref != cabs[0] {
		t.Fatal(m)
	}
	if err := os.WriteFile(filepath.Join(dir, "soft.wav"), []byte("invalid wave"), 0600); err != nil {
		t.Fatal(err)
	}
	bad := Execute(t.Context(), "search", []byte(`{"kind":"ir","query":"soft"}`)).Assets[0].Ref
	bad.Role = "cab"
	r = pairRequest(t, heads[1:], []Ref{bad}, "smooth")
	if r.Status != "no_comparable_audio" || r.Count != 0 || r.Recommendation.Rejected[0].Code != Unsupported.Error() {
		t.Fatal(r, r.Recommendation)
	}
}

func TestRecommendCabClips(t *testing.T) {
	dir, heads, cabs := pairAssets(t)
	raw, err := os.ReadFile(filepath.Join(dir, "first.nam"))
	if err != nil {
		t.Fatal(err)
	}
	loud := bytes.ReplaceAll(raw, []byte("0.35"), []byte("35"))
	if err := os.WriteFile(filepath.Join(dir, "loud.nam"), loud, 0600); err != nil {
		t.Fatal(err)
	}
	amp := Execute(t.Context(), "search", []byte(`{"kind":"nam","query":"loud"}`)).Assets[0].Ref
	amp.Role = "amp_head"
	r := pairRequest(t, []Ref{amp, heads[0]}, cabs[:1], "bright")
	v := r.Recommendation
	if r.Count != 1 || v.Clipped != 1 || v.Skipped != 0 || v.Rejected[0] != (RejectedPair{1, 1, "clipped"}) || v.Matches[0].Asset.ID != heads[0].ID {
		t.Fatal(r, v)
	}
}

func TestCabStereoFeatures(t *testing.T) {
	x := evaluationRiff()
	y := make([]float32, len(x))
	for i, v := range x {
		y[i] = -v
	}
	mono, err := features(x)
	if err != nil {
		t.Fatal(err)
	}
	// Opposite signs preserve all power ratios. Only double-precision
	// accumulation order differs, so allow 1e-9 dB of rounding.
	opposed, err := features(x, y)
	if err != nil {
		t.Fatal(err)
	}
	d := MatchTone(mono, Profile{Features: opposed}, "similar").Distance
	if math.IsNaN(d) || d > 1e-9 {
		t.Fatal(mono, opposed, d)
	}
	clear(y)
	// With only one active channel RMS falls by sqrt(2), peak is unchanged.
	right, err := features(y, x)
	if err != nil || math.Abs(right.Crest-mono.Crest-10*math.Log10(2)) > 1e-9 {
		t.Fatal(right, err)
	}
	t.Logf("opposite polarity distance %.3g dB, single-channel crest change %.5f dB", d, right.Crest-mono.Crest)
}

func TestRecommendCabMono(t *testing.T) {
	_, heads, cabs := pairAssets(t)
	call := func(c []Ref, require bool) Result {
		q := map[string]any{"target": Target{Style: "bright"}, "heads": heads[:1], "cabs": c, "nam_factor": 2, "tail_ms": 30}
		if require {
			q["require_mono"] = true
		}
		args, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		return Execute(t.Context(), "recommend", args)
	}
	r := call(cabs, false)
	if r.Count != 2 || r.Recommendation.Matches[0].Cab.Ref != cabs[1] {
		t.Fatal("stereo ranking changed", r.Code)
	}
	raw, err := json.Marshal(r)
	if err != nil || !bytes.Contains(raw, []byte(`"mono_cancelled":true`)) || !strings.Contains(strings.Join(r.Hints, " "), "mono") {
		t.Error("missing mono warning", err, r.Hints)
	}
	top, other := r.Recommendation.Matches[0], r.Recommendation.Matches[1]
	a, b := top.CabLevels, other.CabLevels
	if a == nil || a.RMS <= 0 || a.MonoRMS != 0 || a.MonoDB != nil || !a.Cancelled || !a.Opposed || a.Correlation == nil || math.Abs(*a.Correlation+1) > 1e-12 || a.VsTopDB != 0 {
		t.Fatal(a)
	}
	if b == nil || b.MonoDB == nil || math.Abs(*b.MonoDB) > 1e-12 || b.Cancelled || b.Opposed || b.VsTopDB != 20*math.Log10(b.RMS/a.RMS) {
		t.Fatal(b)
	}
	for _, match := range r.Recommendation.Matches {
		guide, err := json.Marshal(match.Guide)
		if err != nil || bytes.Contains(guide, []byte("require_mono")) {
			t.Fatal(err)
		}
		g := Execute(t.Context(), "guide", guide)
		if len(g.Measurements) != 3 {
			t.Fatal(g.Code)
		}
		m := g.Measurements[0]
		if m.MonoRMS != match.CabLevels.MonoRMS || m.level() != match.CabLevels.RMS || *m.Correlation != *match.CabLevels.Correlation {
			t.Fatal("guide mismatch", match.CabLevels)
		}
	}
	mono := call(cabs, true)
	if mono.Count != 1 || mono.Recommendation.Matches[0].Cab.Ref != cabs[0] || mono.HasMore {
		t.Fatal("mono ranking", mono.Code, mono.Count)
	}
	v := mono.Recommendation
	if !v.RequireMono || v.Matches[0].CabLevels.VsTopDB != 0 || v.Examined != 2 || v.Clipped != 0 || v.Skipped != 1 || len(v.Rejected) != 1 || v.Rejected[0] != (RejectedPair{1, 2, "mono_cancelled"}) || v.Matches[0].ResponseScore != 0 {
		t.Fatal(v)
	}
	none := call(cabs[1:], true)
	if none.Status != "no_comparable_audio" || none.Count != 0 || none.Recommendation.Skipped != 1 || none.HasMore {
		t.Fatal(none.Code, none.Status)
	}
}

func TestRecommendCabMonoPartial(t *testing.T) {
	dir, heads, cabs := pairAssets(t)
	// Right is exactly -L/2 or silent. Both cases have audible mono.
	// The sum/energy ratios are sqrt(0.1) and sqrt(0.5). Scaling a PCM
	// tap by 1/2 is exact, so allow only accumulation roundoff in dB.
	for _, tc := range []struct {
		name  string
		right int16
		want  float64
	}{
		{"partial", -6000, -10}, {"single", 0, 10 * math.Log10(.5)},
	} {
		ir := pairIR(12000, true)
		for _, i := range []int{46, 50} {
			binary.LittleEndian.PutUint16(ir[i:], uint16(tc.right))
		}
		if err := os.WriteFile(filepath.Join(dir, tc.name+".wav"), ir, 0600); err != nil {
			t.Fatal(err)
		}
		query, _ := json.Marshal(Query{Kind: "ir", Query: tc.name})
		cab := Execute(t.Context(), "search", query).Assets[0].Ref
		cab.Role = "cab"
		raw, _ := json.Marshal(recommendRequest{RequireMono: new(true), Heads: heads[:1], Cabs: []Ref{cab}, Target: Target{Style: "bright"}})
		r := Execute(t.Context(), "recommend", raw)
		if r.Count != 1 || r.Recommendation.Skipped != 0 {
			t.Fatal(tc.name, r.Code)
		}
		v := r.Recommendation.Matches[0].CabLevels
		if v.Cancelled || v.MonoDB == nil || math.Abs(*v.MonoDB-tc.want) > 1e-9 || v.Opposed != (tc.right < 0) || (v.Correlation == nil) != (tc.right == 0) {
			t.Fatal(tc.name, v)
		}
		if v.Opposed {
			if !strings.Contains(strings.Join(r.Hints, " "), "mono_db") {
				t.Fatal(r.Hints)
			}
			mixed := pairRequest(t, heads[:1], []Ref{cabs[1], cab}, "bright")
			hints := strings.Join(mixed.Hints, " ")
			if mixed.Count != 2 || !strings.Contains(hints, "require_mono") || !strings.Contains(hints, "mono_db") {
				t.Fatal("mixed cancellation warnings", hints)
			}
		}
		b, err := json.Marshal(r)
		if err != nil || !bytes.Contains(b, []byte("require_mono")) {
			t.Fatal(err)
		}
	}
}
