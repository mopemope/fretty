package main

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

func toneFixture(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(path, append([]byte("model_dir = '"+dir+"'\n"), data...), 0600); err != nil {
		t.Fatal(err)
	}
	nam, err := os.ReadFile("../../internal/nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test.nam"), nam, 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestToneCLI(t *testing.T) {
	dir := toneFixture(t)
	call := func(input string, args ...string) (string, toneplan.Result) {
		t.Helper()
		var out bytes.Buffer
		code := runTone(args, strings.NewReader(input), &out)
		var r toneplan.Result
		if err := json.Unmarshal(out.Bytes(), &r); err != nil || strings.Contains(out.String(), dir) || r.Version != 1 || (code == 0) != (r.Code == "ok") {
			t.Fatal(out.String(), err)
		}
		return out.String(), r
	}
	_, r := call("{}", "search", "--json")
	if r.Count != 1 {
		t.Fatal(r)
	}
	a := r.Assets[0]
	raw := fmt.Sprintf(`{"plans":[{"version":1,"amp":{"id":%q,"sha256":%q,"role":"amp_cab"}}]}`, a.ID, a.SHA)
	plan, r := call(raw, "plan", "--json")
	if r.Count != 1 {
		t.Fatal(r)
	}
	_, r = call(plan, "evaluate", "--json", "--stage")
	if r.Batch == "" || len(r.Measurements) != 1 {
		t.Fatal(r)
	}
	for _, args := range [][]string{nil, {"plan", "--json"}, {"evaluate", "--json"}, {"search", "--json"}, {"import", "file", "a", "b", "c"}} {
		if _, r := call(`{"path":"/tmp/private"}`, args...); r.Code != "invalid_request" {
			t.Fatal(r)
		}
	}
}
