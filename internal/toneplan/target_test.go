package toneplan

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestTarget(t *testing.T) {
	for _, style := range Styles() {
		r := Execute(t.Context(), "target", fmt.Appendf(nil, `{"artist":"架空楽団","song":"空色時計","section":"ソロ","era":"1990s","style":%q,"bass":"full","effects":["delay"]}`, style))
		x := r.Target
		if x == nil || x.Style != style || x.Song != "空色時計" || x.Bass != "full" || r.NextAction != "tone_recommend" || r.Batch != "" {
			t.Fatal(style, r)
		}
		if style == "lead" && (x.Gain != "high" || x.Middle != "forward" || x.Sustain != "long") {
			t.Fatal(x)
		}
		if !x.valid() {
			t.Fatal(x)
		}
	}
	for _, bad := range []string{`{}`, `{"artist":"A"}`, `{"style":"other"}`, `{"style":"rock","gain":"extreme"}`, `{"style":"rock","artist":"/private"}`, `{"style":"rock","effects":["delay","delay"]}`, `{"style":"lead","amp_terms":["1","2","3","4","5"]}`, `{"style":"lead","amp_terms":[null]}`, `{"style":"lead","amp_terms":["Bearer token"]}`, `{"style":"lead","preferred_role":"cab"}`, `{"style":"lead","stage":true}`, `{"style":"rock","style":"metal"}`} {
		for _, op := range []string{"target", "recommend"} {
			input := bad
			if op == "recommend" {
				input = `{"target":` + bad + "}"
			}
			if r := Execute(t.Context(), op, []byte(input)); r.Code != Invalid.Error() {
				t.Fatal(op, input, r)
			}
		}
	}
}

func TestRecommendGuide(t *testing.T) {
	dir := mixedFolder(t)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	raw, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"Warm", "Bright", "Clean Twin", "Lead", "Jazz", "Metal", "JCM800 High-Gain"} {
		if err := os.WriteFile(filepath.Join(dir, name+".nam"), []byte(string(raw)+strings.Repeat(" ", i)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(dir, "duplicate.nam"), raw, 0600); err != nil {
		t.Fatal(err)
	}
	for _, style := range []string{"jazz", "metal"} {
		g := Execute(t.Context(), "guide", fmt.Appendf(nil, `{"style":%q}`, style))
		if g.Count != 3 || !strings.EqualFold(g.Candidates[0].Name, style+".nam") || !g.HasMore {
			t.Fatal(g)
		}
	}
	// An exact query wins even with a competing style.
	g := Execute(t.Context(), "guide", []byte(`{"style":"metal","query":"Jazz"}`))
	if g.Count != 1 || g.Candidates[0].Name != "Jazz.nam" {
		t.Fatal(g)
	}
	r := Execute(t.Context(), "target", []byte(`{"style":"lead","artist":"Jazz","song":"Bright","amp_terms":["JCM800"]}`))
	data, err := json.Marshal(map[string]*Target{"target": r.Target})
	if err != nil {
		t.Fatal(err)
	}
	rec := Execute(t.Context(), "recommend", data)
	v := rec.Recommendation
	if rec.Count != 3 || v == nil || v.Total != 8 || v.Examined != 8 || v.Skipped != 1 || !rec.HasMore || rec.Batch != "" {
		t.Fatal(rec, v)
	}
	first := v.Matches[0]
	if first.Asset.Name != "JCM800 High-Gain.nam" || first.Asset.Role != "要確認" || first.MetadataScore != 8 || !slices.Equal(first.MetadataMatches, []string{"amp_terms", "gain"}) || first.ResponseScore != 0 || v.Matches[1].Asset.Name != "Lead.nam" {
		t.Fatal(v)
	}
	a := first.Asset.Ref
	if x := selectedTarget(t, a); x.Status != Unknown.Error() {
		t.Fatal(x)
	}
	a.Role = "amp_head"
	if x := selectedTarget(t, a); x.Status != Missing.Error() {
		t.Fatal(x)
	}
	a.Role = "amp_cab"
	if x := selectedTarget(t, a); x.PlanResult == nil || x.PlanResult.Plans[0].Style != "lead" {
		t.Fatal(x)
	}
	b, err := json.Marshal(rec)
	if err != nil || strings.Contains(string(b), dir) || LatestBatchID() != "" {
		t.Fatal(string(b), err)
	}
}

func selectedTarget(t *testing.T, a Ref) Result {
	t.Helper()
	data, err := json.Marshal(map[string]any{"amp": a, "style": "lead"})
	if err != nil {
		t.Fatal(err)
	}
	return Execute(t.Context(), "guide", data)
}

func TestRecommendLimitAndFailures(t *testing.T) {
	_, c, _ := fixture(t)
	x := Target{Style: "metal"}
	for i := range SimilarPage + 1 {
		e := c.Entries[0]
		e.Hash = fmt.Sprintf("%064x", i)
		c.Entries = append(c.Entries, e)
	}
	r := (ranker{Target: x}).recommend(t.Context(), c, config.Audio{}, RenderSettings{})
	if r.Count != 1 || r.Recommendation.Examined != SimilarPage || !r.HasMore || len(r.Hints) == 0 {
		t.Fatal(r)
	}
	c.Entries = c.Entries[1:]
	if r := (ranker{Target: x}).recommend(t.Context(), c, config.Audio{}, RenderSettings{}); r.Count != 0 || r.Status != "no_comparable_audio" || r.Recommendation.Skipped != SimilarPage {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := (ranker{Target: x}).recommend(ctx, c, config.Audio{}, RenderSettings{}); r.Code != cancelled.Error() {
		t.Fatal(r)
	}
}

func TestTargetDirections(t *testing.T) {
	peers := []RecommendedNAM{{}}
	f := Features{Low: -1, PalmLow: -1, Mid: 1, High: 1, Crest: 1, Picking: 1, Sustain: 1}
	x := Target{Bass: "tight", Middle: "forward", Treble: "bright", Attack: "sharp", Dynamics: "responsive", Sustain: "long"}
	y := Target{Bass: "full", Middle: "scooped", Treble: "smooth", Attack: "soft", Dynamics: "compressed", Sustain: "short"}
	if x.response(f, peers, "") != 1 || y.response(f, peers, "") != -1 || x.response(f, peers, "amp_head") != 0 {
		t.Fatal("incorrect direction or mixed roles")
	}
	if (Target{Dynamics: "compressed"}).response(f, peers, "") != -1 {
		t.Fatal("picking contrast ignored")
	}
	x = Target{Style: "clean", Gain: "clean", PreferredRole: "amp_head"}
	if x.preference([]string{"Unclean.nam"}, "", 0).points != 0 || x.preference([]string{"クリーン"}, "amp_head", 0).points != 8 {
		t.Fatal("token or role matching")
	}
}

func TestRecommendMeasuredOrder(t *testing.T) {
	dir, c, _ := fixture(t)
	raw, err := os.ReadFile(c.Entries[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"other":   strings.Replace(string(raw), "-0.5, 1, 3", "-0.5, 1, 0.5", 1),
		"clipped": strings.ReplaceAll(string(raw), "0.35", "35"),
	} {
		if err := os.WriteFile(filepath.Join(dir, name+".nam"), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	c, err = c.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	var winner string
	for _, treble := range []string{"smooth", "bright"} {
		x := Target{Style: "clean", Treble: treble}
		r := (ranker{Target: x}).recommend(t.Context(), c, config.Audio{}, RenderSettings{})
		if r.Count != 2 || r.Recommendation.Clipped != 1 {
			t.Fatal(r.Recommendation)
		}
		a, b := r.Recommendation.Matches[0], r.Recommendation.Matches[1]
		if a.Asset.ID == winner || a.Score <= b.Score || (a.Features.High > b.Features.High) != (treble == "bright") {
			t.Fatal(treble, a, b)
		}
		winner = a.Asset.ID
	}
}

func TestRecommendRender(t *testing.T) {
	c, base := calibratedPlan(t, "4")
	setDeviceReference(t, "0")
	// Identical networks at different calibrated input levels tie at unity.
	path := c.Entries[0].Path
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	second := strings.Replace(string(raw), `"input_level_dbu":4`, `"input_level_dbu":0`, 1)
	if err := os.WriteFile(filepath.Join(filepath.Dir(path), "second.nam"), []byte(second), 0600); err != nil {
		t.Fatal(err)
	}
	opts := map[string]any{"nam_factor": 4.0, "auto_nam": true, "amp_knob_db": 6.0, "amp_level_trim": true, "drive_2x": true, "bpm": 97.0, "tail_ms": 30.0}
	call := func(op string, settings map[string]any) Result {
		t.Helper()
		q := map[string]any{"target": Target{Style: "bright", Treble: "bright"}}
		if op == "similar" {
			q = map[string]any{"reference": map[string]string{"id": base.Amp.ID, "sha256": base.Amp.SHA}}
		}
		for k, v := range settings {
			q[k] = v
		}
		data, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		r := Execute(t.Context(), op, data)
		if r.Code != "ok" || op == "recommend" && r.Count != 2 || op == "similar" && r.Count != 1 {
			t.Fatal(op, r.Code, r.Count, r.Recommendation, r.Hints)
		}
		return r
	}
	legacy := call("recommend", nil)
	checkRender(t, legacy, nil, nil)
	if legacy.Recommendation.Matches[0].Score != legacy.Recommendation.Matches[1].Score || call("similar", nil).Similarity.Matches[0].Distance != 0 {
		t.Fatal("expected raw tie")
	}
	explicit := call("recommend", map[string]any{"nam_factor": 1.0})
	for i, p := range explicit.Recommendation.Matches {
		if p.Features != legacy.Recommendation.Matches[i].Features || p.TruePeak != legacy.Recommendation.Matches[i].TruePeak {
			t.Fatal("explicit unity", i, p, legacy.Recommendation.Matches[i])
		}
	}
	r := call("recommend", opts)
	effective := map[string]any{"nam_factor": 4.0, "auto_nam": true, "amp_knob_db": 6.0, "amp_level_trim": true, "amp_level_trim_db": -3.0, "drive_2x": true, "bpm": 97.0, "tail_ms": 30.0}
	checkRender(t, r, opts, effective)
	s := call("similar", opts)
	checkRender(t, s, opts, effective)
	ref, other := s.Similarity.Reference, s.Similarity.Matches[0]
	if other.Distance <= 0 || ref.AutoNAMDB == nil || *ref.AutoNAMDB != -4 || other.AutoNAMDB == nil || *other.AutoNAMDB != 0 {
		t.Fatal(ref, other)
	}
	a, b := r.Recommendation.Matches[0], r.Recommendation.Matches[1]
	if a.Score <= b.Score || a.Features.High <= b.Features.High {
		t.Fatal("calibrated ranking", a, b)
	}
	for _, p := range []Profile{a.Profile, b.Profile} {
		want := ref
		if p.Asset.ID != base.Amp.ID {
			want = other.Profile
		}
		if !reflect.DeepEqual(p, want) || p.Tail == nil || p.OversampleDelayFrames == nil || *p.OversampleDelayFrames == 0 {
			t.Fatal("profile mismatch", p, want)
		}
	}
	p, err := Resolve(c, base, config.Preset{})
	if err != nil {
		t.Fatal(err)
	}
	p.Rig.Drive2x = true
	p.Rig.Blocks[0].AmpGain = dsp.AmpGain{DB: 6, Compensate: true}
	dry := evaluationRiff()
	direct, err := RenderRig(t.Context(), p, dry, new(0.0), 4, 97, 30)
	if err != nil {
		t.Fatal(err)
	}
	want, err := features(direct.Audio[0][:len(dry)])
	if err != nil || want != ref.Features || direct.TruePeak != ref.TruePeak || direct.InputTrim != ref.InputTrim {
		t.Fatal(err, want, ref)
	}
	if p := (Profile{TruePeak: .9, RenderDetails: RenderDetails{Tail: &Tail{FullPeak: 1}}}); !p.clipped() {
		t.Fatal("missed tail overload")
	}
}

func TestRecommendGuideRender(t *testing.T) {
	_, heads, cabs := pairAssets(t)
	q := recommendRequest{Target: Target{Style: "bright", Treble: "bright"}, Heads: heads[:1], Cabs: cabs, RenderSettings: RenderSettings{NAMFactor: new(2), AutoNAM: new(true), AmpKnobDB: new(3), TailMS: new(25)}}
	data, err := json.Marshal(q)
	if err != nil {
		t.Fatal(err)
	}
	r := Execute(t.Context(), "recommend", data)
	if r.Count != 2 {
		t.Fatal(r.Code, r.Recommendation)
	}
	req := map[string]any{"nam_factor": 2.0, "auto_nam": true, "amp_knob_db": 3.0, "tail_ms": 25.0}
	effective := map[string]any{"nam_factor": 2.0, "auto_nam": true, "amp_knob_db": 3.0, "tail_ms": 25.0, "bpm": 120.0, "drive_2x": false}
	checkRender(t, r, req, effective)
	top := r.Recommendation.Matches[0]
	if top.Cab.Ref != cabs[1] || top.Guide == nil || top.Tail == nil || top.InputTrim == "" {
		t.Fatal(top)
	}
	for _, styleOnly := range []bool{false, true} {
		if styleOnly {
			top.Guide.Target = nil
		}
		data, err := json.Marshal(top.Guide)
		if err != nil {
			t.Fatal(err)
		}
		g := Execute(t.Context(), "guide", data)
		if g.PlanResult == nil || g.Plans != nil || g.Batch != "" || len(g.Measurements) != 3 || g.NextAction != "compare" {
			t.Fatal(g.Code, g.Hints)
		}
		checkRender(t, g, req, effective)
		i := 0
		if styleOnly {
			i = 2
		}
		flat := g.Measurements[i]
		if flat.TruePeak != top.TruePeak || !reflect.DeepEqual(flat.RenderDetails, top.RenderDetails) {
			t.Fatal(flat, top)
		}
		if p := Execute(t.Context(), "prepare", data); p.Code != "invalid_request" || p.Batch != "" {
			t.Fatal(p.Code)
		}
	}
}

func TestRecommendRenderClipping(t *testing.T) {
	c, _ := calibratedPlan(t, "4")
	// Raise just the output scale so that the wet trim clears the overload.
	path := c.Entries[0].Path
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(string(raw), "1, 0.35\n  ]", "1, 0.6\n  ]", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	c, err = c.Rescan()
	if err != nil {
		t.Fatal(err)
	}
	target := Target{Style: "bright"}
	options := RenderSettings{AmpKnobDB: new(12)}
	loud := (ranker{Target: target}).recommend(t.Context(), c, config.Audio{}, options)
	if loud.Count != 0 || loud.Recommendation.Clipped != 1 || loud.Status != "no_comparable_audio" {
		t.Fatal(loud.Recommendation)
	}
	options.AmpLevelTrim = new(true)
	trimmed := (ranker{Target: target}).recommend(t.Context(), c, config.Audio{}, options)
	if trimmed.Count != 1 || trimmed.Recommendation.Clipped != 0 {
		t.Fatal(trimmed.Recommendation)
	}
}

func TestGuideRenderValidation(t *testing.T) {
	_, p := calibratedPlan(t, "4")
	amp, _ := json.Marshal(p.Amp)
	for _, tc := range []struct{ op, body string }{
		{"guide", `{"nam_factor":1}`},
		{"guide", `{"amp":` + string(amp) + `,"amp_knob_db":13}`},
		{"prepare", `{"amp":` + string(amp) + `,"auto_nam":false}`},
		{"recommend", `{"target":{"style":"clean"},"nam_factor":3}`},
		{"similar", fmt.Sprintf(`{"reference":{"id":%q,"sha256":%q},"bpm":0}`, p.Amp.ID, p.Amp.SHA)},
	} {
		if r := Execute(t.Context(), tc.op, []byte(tc.body)); r.Code != "invalid_request" || r.Batch != "" {
			t.Fatal(tc.op, r.Code)
		}
	}
}
