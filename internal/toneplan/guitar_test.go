package toneplan

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestGuitarExperiments(t *testing.T) {
	for _, tc := range []struct {
		g    Guitar
		want Adjustment
	}{
		{Guitar{Name: "Fender Player Stratocaster HSS"}, Adjustment{"middle_db", 1}},
		{Guitar{Name: "ストラト"}, Adjustment{"middle_db", 1}},
		{Guitar{Name: "テレキャス"}, Adjustment{"treble_db", -1}},
		{Guitar{Name: "Gibson Les Paul Standard"}, Adjustment{"bass_db", -1}},
		{Guitar{Name: "レスポール"}, Adjustment{"bass_db", -1}},
		{Guitar{Name: "Strat", Pickup: "humbucker"}, Adjustment{"bass_db", -1}},
		{Guitar{Name: "Tele", Pickup: "single", Position: "neck"}, Adjustment{"bass_db", -1}},
		{Guitar{Name: "Tele", Position: "bridge", Tone: "dark"}, Adjustment{"treble_db", 1}},
		{Guitar{Name: "Custom", Output: "low", Tone: "bright"}, Adjustment{"amp_gain_db", 1}},
		{Guitar{Name: "Television"}, Adjustment{}},
		{Guitar{Name: "Tele", Tone: "balanced"}, Adjustment{}},
	} {
		if got, _ := tc.g.experiment(); got != tc.want {
			t.Errorf("%+v: %+v", tc.g, got)
		}
	}
}

func TestGuitarComparison(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	base.Version, base.Gain, base.GateDB = 4, -2, -60
	base.FX = &Effects{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 200, Mix: .25}}}
	call := func(args map[string]any, di bool) Result {
		raw, err := json.Marshal(map[string]any{"suggest": args})
		if err != nil {
			t.Fatal(err)
		}
		return ExecuteGuitar(t.Context(), raw, di)
	}
	read := func() Result { return ExecuteGuitar(t.Context(), []byte("{}"), false) }
	if r := read(); r.Code != "guitar_not_selected" {
		t.Fatal(r)
	}
	if err := ChangeGuitar("set", Guitar{Name: "My Telecaster"}); err != nil {
		t.Fatal(err)
	}
	selected := read()
	if selected.Guitar == nil || selected.Guitar.Name != "My Telecaster" {
		t.Fatal(selected)
	}
	args := map[string]any{"base": base, "guitar_id": selected.Guitar.ID, "tail_ms": 100}
	r := call(args, false)
	checkRender(t, r, map[string]any{"tail_ms": 100.0}, map[string]any{"drive_2x": false, "bpm": 120.0, "tail_ms": 100.0})
	delete(args, "tail_ms")
	if r.Code != "ok" || r.GuitarChange == nil || *r.GuitarChange != (Adjustment{"treble_db", -1}) || len(r.Measurements) != 2 || r.PlanResult == nil || len(r.PlanResult.Plans) != 2 || LatestBatchID() != "" {
		t.Fatal(r)
	}
	a, b := r.PlanResult.Plans[0], r.PlanResult.Plans[1]
	if a.Treble != base.Treble || b.Treble != a.Treble-1 || b.Gain != base.Gain || b.GateDB != base.GateDB || b.FX == nil || *b.FX != *base.FX {
		t.Fatal(a, b)
	}
	raw, _ := json.Marshal(r.PlanResult)
	if strings.Contains(string(raw), "Telecaster") || strings.Contains(string(raw), selected.Guitar.ID) {
		t.Fatal("guitar leaked into plans")
	}
	args["target"] = Target{Style: "bright"}
	if x := call(args, false); x.Code != "no_guitar_suggestion" || x.PlanResult != nil {
		t.Fatal(x)
	}
	delete(args, "target")
	args["locked"] = Locks{"treble_db"}
	if x := call(args, false); x.Code != "no_guitar_suggestion" || x.PlanResult != nil {
		t.Fatal(x)
	}
	delete(args, "locked")
	// A bass cut can raise relative treble against a warm target.
	if err := ChangeGuitar("set", Guitar{Name: "My Telecaster", Pickup: "humbucker"}); err != nil {
		t.Fatal(err)
	}
	args["guitar_id"] = read().Guitar.ID
	args["target"] = Target{Style: "warm"}
	if x := call(args, false); x.Code != "no_guitar_suggestion" || x.PlanResult != nil || len(x.Measurements) != 2 || x.Measurements[1].TargetCheck == nil || x.Measurements[1].TargetCheck.Treble != "opposite" {
		t.Fatal("cross-band target conflict", x.Code)
	}
	delete(args, "target")
	if err := ChangeGuitar("set", Guitar{Name: "My Telecaster", Output: "high"}); err != nil {
		t.Fatal(err)
	}
	if x := call(args, false); x.Code != "guitar_changed" || x.Guitar != nil || r.CheckGuitar().PlanResult != nil {
		t.Fatal(x)
	}
	args["guitar_id"] = read().Guitar.ID
	args["selection_id"] = selectFeedbackDI(t, steppedDI())
	if x := call(args, false); x.Code != "invalid_request" || x.Guitar != nil {
		t.Fatal(x)
	}
	if x := call(args, true); x.Code != "ok" || x.DI == nil || x.GuitarChange == nil || x.PlanResult == nil || x.Measurements[1].Settings.Gain != -3 {
		t.Fatal(x)
	}
	if err := ChangeGuitar("remove", Guitar{Name: "My Telecaster"}); err != nil || read().Code != "guitar_not_selected" {
		t.Fatal(err)
	}
}

func TestGuitarStorage(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	file := filepath.Join(dir, "fretty", "guitars", selectedFile)
	if _, _, err := ListGuitars(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Dir(file)); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if err := ChangeGuitar("set", Guitar{Name: "テレキャス"}); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(file); err != nil || st.Mode().Perm() != 0600 {
		t.Fatal(st, err)
	}
	for _, bad := range []string{"{}", `{"guitars":[{"name":"X"},{"name":"X"}]}`, `{"guitars":[{"name":"Y","pickup":"bad"}]}`} {
		if err := os.WriteFile(file, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if err := ChangeGuitar("set", Guitar{Name: "Other"}); err == nil {
			t.Fatal("overwrote malformed store")
		}
		if data, err := os.ReadFile(file); err != nil || string(data) != bad {
			t.Fatal(err)
		}
	}
	if err := os.Rename(file, file+".bak"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("selected.json.bak", file); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ListGuitars(); err == nil {
		t.Fatal("read symlink")
	}
}
