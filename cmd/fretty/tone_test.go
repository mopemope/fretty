package main

import (
	"bytes"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/toneplan"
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
	req := fmt.Sprintf(`{"reference":{"id":%q,"sha256":%q}}`, a.ID, a.SHA)
	_, matches := call(req, "similar", "--json")
	if matches.Code != "ok" || matches.Similarity == nil || matches.Similarity.Goal != "similar" || matches.Similarity.Total != 0 || matches.Similarity.Reference.Asset.ID != a.ID {
		t.Fatal(matches)
	}
	raw := fmt.Sprintf(`{"plans":[{"version":1,"amp":{"id":%q,"sha256":%q,"role":"amp_cab"}}]}`, a.ID, a.SHA)
	plan, r := call(raw, "plan", "--json")
	if r.Count != 1 {
		t.Fatal(r)
	}
	amp := fmt.Sprintf(`{"id":%q,"sha256":%q,"role":"amp_cab"}`, a.ID, a.SHA)
	input := fmt.Sprintf(`{"base":{"version":1,"amp":%s},"target":{"version":3,"amp":%s,"middle_db":3}}`, amp, amp)
	_, fit := call(input, "match", "--json")
	if fit.Code != "ok" || fit.Count != 2 || fit.Match == nil || fit.PlanResult == nil || fit.Batch != "" {
		t.Fatal(fit)
	}
	payload, err := json.Marshal(fit.PlanResult)
	if err != nil {
		t.Fatal(err)
	}
	if _, eval := call(string(payload), "evaluate", "--json"); eval.Code != "ok" || len(eval.Measurements) != 2 {
		t.Fatal(eval)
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

// Pin the v1 wire text independently of the current plan generator and TUI.
func TestLegacyProposalHandoff(t *testing.T) {
	toneFixture(t)
	var out bytes.Buffer
	if runTone([]string{"search", "--json"}, strings.NewReader("{}"), &out) != 0 {
		t.Fatal(out.String())
	}
	var result toneplan.Result
	if err := json.Unmarshal(out.Bytes(), &result); err != nil || len(result.Assets) != 1 || result.Assets[0].Role != "要確認" {
		t.Fatal(err, out.String())
	}
	a := result.Assets[0]
	const warning = "収録用途は申告値。音量と音質は別に確認してください"
	legacy := fmt.Sprintf(`{"version":1,"count":1,"code":"ok","plans":[{"version":1,"amp":{"id":%q,"sha256":%q,"role":"amp_cab"},"reason":"基準","warnings":[%q]}]}`, a.ID, a.SHA, warning)
	evaluate := func(input string, want int) toneplan.Result {
		t.Helper()
		out.Reset()
		code := runTone([]string{"evaluate", "--json", "--stage"}, strings.NewReader(input), &out)
		var r toneplan.Result
		if code != want || json.Unmarshal(out.Bytes(), &r) != nil {
			t.Fatal(code, out.String())
		}
		return r
	}
	r := evaluate(legacy, 0)
	dir := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "fretty-tone")
	path := filepath.Join(dir, r.Batch+".plan")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	batches, err := toneplan.Batches()
	if err != nil || len(batches) != 1 || len(batches[0].Plans) != 1 {
		t.Fatal(err, batches)
	}
	plan := batches[0].Plans[0]
	if plan.Reason != "基準" || len(plan.Warnings) != 1 || plan.Warnings[0] != warning {
		t.Fatal(plan)
	}
	for _, field := range []string{"基準", warning} {
		if bad := evaluate(strings.Replace(legacy, field, "arbitrary", 1), 1); bad.Code != "invalid_request" || bad.Batch != "" {
			t.Fatal(bad)
		}
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("existing proposal changed", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 1 {
		t.Fatal("unexpected queue contents", entries, err)
	}
}
