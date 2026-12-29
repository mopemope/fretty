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
	for _, s := range []string{`"heads":[]`, `"heads":null,"cabs":null`, `"cabs":[]`, `"heads":[],"cabs":[]`} {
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
