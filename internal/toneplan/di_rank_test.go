package toneplan

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/recording"
)

func TestDIRanking(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir, heads, cabs := pairAssets(t)
	access := RankingAccess{DI: true, Guitar: true}
	id := selectFeedbackDI(t, steppedDI())
	args := map[string]any{"target": Target{Style: "crunch", Dynamics: "responsive", Sustain: "long"}, "selection_id": id}
	data := func() []byte {
		b, err := json.Marshal(args)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	if r := Execute(t.Context(), "recommend", data()); r.Code != "invalid_request" || r.DI != nil {
		t.Fatal(r.Code)
	}
	run := func() Result { return access.Recommend(t.Context(), data()) }
	delete(args, "selection_id")
	if plain := run(); plain.Count != 2 || plain.DI != nil || plain.Recommendation.Matches[0].Performance != nil {
		t.Fatal("implicit DI")
	}
	args["selection_id"] = id
	raw := run()
	if raw.Count != 2 || raw.DI == nil || raw.DI.ID != id || raw.Recommendation.Matches[0].Performance == nil || raw.Recommendation.Matches[0].Performance.Contrast == nil {
		t.Fatal(raw.Code, raw.Recommendation)
	}
	if err := ChangeGuitar("set", Guitar{Name: "Private Telecaster"}); err != nil {
		t.Fatal(err)
	}
	g, code := selectedGuitar()
	if code != "ok" {
		t.Fatal(code)
	}
	args["guitar_id"] = g.ID
	args["heads"], args["cabs"] = heads[:1], cabs
	args["nam_factor"], args["tail_ms"] = 2, 30
	args["target"] = Target{Style: "crunch"}
	r := run()
	if r.Count != 2 || r.DI == nil || r.Render == nil {
		t.Fatal(r.Code, r.Recommendation)
	}
	a, b := r.Recommendation.Matches[0], r.Recommendation.Matches[1]
	if a.Cab.Ref != cabs[0] || a.Performance.High >= b.Performance.High || a.GuitarScore <= 0 || a.Tail == nil || !b.CabLevels.Cancelled {
		t.Fatal(a, b)
	}
	wire, err := json.Marshal(r.Recommendation)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{dir, id, g.ID, "Private", "selection_id", "palm_low_db", "hard_decay_db", "hard_crest_db", "hard_minus_soft_db"} {
		if strings.Contains(string(wire), key) {
			t.Fatal("private data or synthetic fields", key)
		}
	}
	args["target"] = Target{Style: "bright"}
	if bright := run(); bright.Count != 2 || bright.Recommendation.Matches[0].Cab.Ref != cabs[1] {
		t.Fatal("explicit target")
	}
	args["require_mono"] = true
	if mono := run(); mono.Count != 1 || mono.Recommendation.Matches[0].Cab.Ref != cabs[0] || mono.Recommendation.Rejected[0].Code != "mono_cancelled" {
		t.Fatal("mono filter")
	}
	x := steppedDI()
	for i := range x {
		if i%60 < 30 {
			x[i] = -.04
		} else {
			x[i] = .04
		}
	}
	next := selectFeedbackDI(t, x)
	if run().Code != "di_changed" || r.CheckDI().Code != "di_changed" {
		t.Fatal("changed selection")
	}
	args["selection_id"] = next
	other := run()
	if other.Count != 1 || other.Recommendation.Matches[0].Performance.Contrast != nil || other.Recommendation.Matches[0].Performance.High == a.Performance.High || len(other.Hints) < 2 {
		t.Fatal("take ignored")
	}
	if recording.ClearDI() != nil || other.CheckDI().Code != "di_not_selected" || run().Code != "di_not_selected" {
		t.Fatal("revocation")
	}
	clear(x)
	args["selection_id"] = selectFeedbackDI(t, x)
	if silent := run(); silent.Code != "no_comparable_audio" || silent.Recommendation != nil {
		t.Fatal(silent.Code)
	}
	x[0] = 1
	args["selection_id"] = selectFeedbackDI(t, x)
	if clipped := run(); clipped.Code != "di_clipped" || clipped.Recommendation != nil {
		t.Fatal(clipped.Code)
	}
}

func TestDIRankingUnavailableTraits(t *testing.T) {
	peers := []RecommendedNAM{{Profile: Profile{Performance: &Performance{High: 3}}}, {Profile: Profile{Performance: &Performance{}}, MetadataScore: 2}}
	target := Target{Treble: "bright", Attack: "sharp", Sustain: "long", Dynamics: "responsive"}
	f := peers[0].rankingFeatures()
	if score := target.response(f, peers, ""); score != 1.5 {
		t.Fatal("unavailable traits diluted treble", score)
	}
	for i := range peers {
		peers[i].Performance.Contrast = new(10.0)
	}
	if score := target.response(peers[0].rankingFeatures(), peers, ""); score != .75 {
		t.Fatal("measured contrast omitted", score)
	}
}
