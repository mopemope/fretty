package toneplan

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
)

func TestGuideCatalog(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_CONFIG_DIRS", root)
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write := func(path string, data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	check := func(input, want string) Result {
		t.Helper()
		r := Execute(t.Context(), "guide", []byte(input))
		if r.GuideResult == nil || r.Status != want || r.NextAction == "" || r.PlanResult != nil {
			t.Fatalf("%+v %+v", r, r.GuideResult)
		}
		return r
	}
	check("{}", "model_dir_unset")
	dir := filepath.Join(root, "models")
	write(path, "model_dir = '"+dir+"'\n"+string(raw))
	check("{}", "model_dir_missing")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	check("{}", "no_nam")
	write(filepath.Join(dir, "cab.wav"), string(testCab))
	write(filepath.Join(dir, "broken.nam"), "{")
	check("{}", "no_nam")
	for i, name := range []string{"Cleaner", "Cleanest", "Cleaned", "Cleans", "Unclean", "Clean Deluxe", "Clean"} {
		write(filepath.Join(dir, fmt.Sprintf("%d.nam", i)), fmt.Sprintf(`{"metadata":{"name":%q,"gear_type":"Full Rig","tags":["glassy"]}}`, name))
	}
	const query = `{"query":"clean"}`
	r := check(query, "candidates")
	if !r.HasMore || len(r.Candidates) != 3 || r.Candidates[0].Name != "Clean" || r.Candidates[1].Name != "Clean Deluxe" || r.Candidates[2].Name != "Cleaner" {
		t.Fatal(r.Candidates)
	}
	old := Execute(t.Context(), "search", []byte(query))
	if len(old.Assets) != 5 || old.Assets[0].Name != "Cleaner" || old.Assets[4].Name != "Unclean" {
		t.Fatal(old)
	}
	check(`{"query":"glassy"}`, "candidates")
	check(`{"query":"clean absent"}`, "no_matching_asset")
	miss := Execute(t.Context(), "search", []byte(`{"query":"clean absent"}`))
	if len(miss.Hints) == 0 || strings.Contains(strings.Join(miss.Hints, " "), "metal") {
		t.Fatal(miss)
	}
	a := r.Candidates[0]
	selected := fmt.Sprintf(`{"amp":{"id":%q,"sha256":%q}}`, a.ID, a.SHA)
	if strings.Count(check(selected, Unknown.Error()).Message, "?") != 1 {
		t.Fatal("expected one question")
	}
	check(strings.Replace(selected, "{", `{"query":"absent",`, 1), NoMatch.Error())
	check(strings.Replace(selected, "}}", `,"role":"amp_head"}}`, 1), Missing.Error())
	check(strings.Replace(selected, "}}", `,"role":"amp_cab"}}`, 1), Unsupported.Error())
	check(selected, Unknown.Error())
	if err := os.Remove(filepath.Join(dir, "6.nam")); err != nil {
		t.Fatal(err)
	}
	check(selected, Changed.Error())
	for _, bad := range []string{`{"amp":{}}`, `{"cab":{}}`, `{"query":"/private"}`, `{"prompt":"private"}`, `{"query":"` + strings.Repeat("x", 97) + `"}`, strings.Repeat(" ", MaxJSON) + "{}"} {
		check(bad, Invalid.Error())
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if Guide(ctx, []byte("{}")).Status != "cancelled" {
		t.Fatal("ignored cancellation")
	}
}

func TestGuideHead(t *testing.T) {
	dir, _, s := fixture(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("model_dir = '"+dir+"'\n"), data...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cab.wav"), testCab, 0600); err != nil {
		t.Fatal(err)
	}
	cab := Execute(t.Context(), "search", []byte(`{"kind":"ir"}`)).Assets[0].Ref
	cab.Role = "cab"
	s.Amp.Role = "amp_head"
	check := func(status string) Result {
		t.Helper()
		data, err := json.Marshal(guideRequest{Amp: &s.Amp, Cab: &cab})
		if err != nil {
			t.Fatal(err)
		}
		r := Guide(t.Context(), data)
		if r.Status != status || (r.PlanResult != nil) != (status == "ready") {
			t.Fatal(r.GuideResult)
		}
		return r
	}
	for _, p := range check("ready").PlanResult.Plans {
		if p.Cab == nil || *p.Cab != cab || p.Amp != s.Amp {
			t.Fatal(p)
		}
	}
	cab.SHA = strings.Repeat("0", 64)
	check(Changed.Error())
	s.Amp.Role = "amp_cab"
	check(Invalid.Error())
}
