package toneplan

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/library"
)

func TestPlayerRanking(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir, heads, cabs := pairAssets(t)
	if err := ChangeGuitar("set", Guitar{Name: "Private Telecaster", Output: "high"}); err != nil {
		t.Fatal(err)
	}
	g, code := selectedGuitar()
	if code != "ok" {
		t.Fatal(code)
	}
	args := map[string]any{"target": Target{Style: "crunch"}, "heads": heads[:1], "cabs": []Ref{cabs[1], cabs[0]}}
	run := func(a RankingAccess) Result {
		t.Helper()
		data, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		return a.Recommend(t.Context(), data)
	}
	both := RankingAccess{Guitar: true, Profile: true}
	plain := run(RankingAccess{})
	if plain.Count != 2 || !reflect.DeepEqual(plain, run(both)) || plain.Recommendation.Matches[0].Cab.Ref != cabs[1] {
		t.Fatal("default changed")
	}
	args["guitar_id"] = g.ID
	if run(RankingAccess{Profile: true}).Code != "invalid_request" {
		t.Fatal("read guitar without permission")
	}
	ranked := run(both)
	if ranked.Count != 2 || ranked.Recommendation.Matches[0].Cab.Ref != cabs[0] || ranked.Recommendation.Matches[0].GuitarScore <= 0 {
		t.Fatal(ranked.Code, ranked.Recommendation)
	}
	raw, err := json.Marshal(ranked)
	if err != nil || strings.Contains(string(raw), g.ID) || strings.Contains(string(raw), "Private") || strings.Contains(string(raw), dir) {
		t.Fatal("leaked context")
	}
	args["use_profile"] = true
	if run(RankingAccess{Guitar: true}).Code != "invalid_request" {
		t.Fatal("read profile without permission")
	}

	for range 3 {
		profileVote(t, library.ToneVote{0, 0, 1})
	}
	if m := run(both).Recommendation.Matches[0]; m.ProfileScore != 0 || m.Cab.Ref != cabs[0] {
		t.Fatal("profile displaced selected guitar")
	}
	args["target"] = Target{Style: "bright"}
	if m := run(both).Recommendation.Matches[0]; m.Cab.Ref != cabs[1] || m.GuitarScore != 0 || m.ProfileScore != 0 {
		t.Fatal("target did not win")
	}
	if err := ChangeGuitar("off", Guitar{}); err != nil {
		t.Fatal(err)
	}
	if ranked.CheckGuitar().Code != "guitar_changed" || run(both).Recommendation != nil {
		t.Fatal("stale selection")
	}
	delete(args, "guitar_id")
	args["target"] = Target{Style: "crunch"}
	if m := run(both).Recommendation.Matches[0]; m.Cab.Ref != cabs[1] || m.ProfileScore <= 0 {
		t.Fatal("profile omitted")
	}
	args["target"] = Target{Style: "crunch", Treble: "balanced"}
	if m := run(both).Recommendation.Matches[0]; m.ProfileScore != 0 {
		t.Fatal("ignored balanced")
	}
}

func TestPlayerRankingNAM(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir, c, _ := fixture(t)
	guideModelDir(t, dir)
	raw, err := os.ReadFile(c.Entries[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.nam"), []byte(strings.Replace(string(raw), "-0.5, 1, 3", "-0.5, 1, 0.5", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	var previous []byte
	for _, tone := range []string{"bright", "dark"} {
		if err := ChangeGuitar("set", Guitar{Name: "Test", Tone: tone}); err != nil {
			t.Fatal(err)
		}
		g, code := selectedGuitar()
		if code != "ok" {
			t.Fatal(code)
		}
		access := RankingAccess{Guitar: true, Profile: true}
		if previous != nil && access.Recommend(t.Context(), previous).Code != "guitar_changed" {
			t.Fatal("stale guitar")
		}
		data := []byte(`{"target":{"style":"crunch"},"guitar_id":"` + g.ID + `","use_profile":true}`)
		if Execute(t.Context(), "recommend", data).Code != "invalid_request" {
			t.Fatal("CLI accepted personalized search")
		}
		r := access.Recommend(t.Context(), data)
		if r.Count != 2 {
			t.Fatal(r.Code, r.Recommendation)
		}
		a, b := r.Recommendation.Matches[0], r.Recommendation.Matches[1]
		if a.GuitarScore <= 0 || a.GuitarScore > 0.5 || a.ProfileScore != 0 || (a.Features.High > b.Features.High) != (tone == "dark") {
			t.Fatal(tone, a, b)
		}
		previous = data
	}
}
