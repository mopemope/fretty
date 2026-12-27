package toneplan

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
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
	r := x.recommend(t.Context(), c, config.Audio{})
	if r.Count != 1 || r.Recommendation.Examined != SimilarPage || !r.HasMore || len(r.Hints) == 0 {
		t.Fatal(r)
	}
	c.Entries = c.Entries[1:]
	if r := x.recommend(t.Context(), c, config.Audio{}); r.Count != 0 || r.Status != "no_comparable_audio" || r.Recommendation.Skipped != SimilarPage {
		t.Fatal(r)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r := x.recommend(ctx, c, config.Audio{}); r.Code != cancelled.Error() {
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
		r := x.recommend(t.Context(), c, config.Audio{})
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
