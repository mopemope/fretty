package main

import (
	"bufio"
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/tonemcp"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

func TestMCPParity(t *testing.T) {
	dir := toneFixture(t)
	// Use a real duplex stream so a response is required before the next call.
	in, w := io.Pipe()
	out, write := io.Pipe()
	defer out.Close()
	defer w.Close()
	go func() { write.CloseWithError(tonemcp.Serve(in, write, true)) }()
	scan := bufio.NewScanner(out)
	send := func(line string) {
		t.Helper()
		if _, err := fmt.Fprintln(w, line); err != nil {
			t.Fatal(err)
		}
	}
	send(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`)
	if !scan.Scan() || !strings.Contains(scan.Text(), "2025-06-18") {
		t.Fatal(scan.Text(), scan.Err())
	}
	send(`{"jsonrpc":"2.0","method":"notifications/initialized"}`)
	id := 1
	compare := func(op, input string) toneplan.Result {
		t.Helper()
		id++
		send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"tone_%s","arguments":%s}}`, id, op, input))
		if !scan.Scan() {
			t.Fatal(scan.Err())
		}
		var response struct {
			ID     int `json:"id"`
			Result struct {
				Data    jsontext.Value `json:"structuredContent"`
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
				IsError bool `json:"isError"`
			} `json:"result"`
		}
		if err := json.Unmarshal(scan.Bytes(), &response); err != nil || response.ID != id || strings.Contains(scan.Text(), dir) || strings.Contains(scan.Text(), "private_key") {
			t.Fatal(scan.Text(), err)
		}
		r := response.Result
		if len(r.Content) != 1 || r.Content[0].Type != "text" || r.Content[0].Text != string(r.Data) {
			t.Fatal(scan.Text())
		}
		args := []string{op, "--json"}
		if op == "stage" {
			args = []string{"evaluate", "--json", "--stage"}
		}
		var buf bytes.Buffer
		exit := runTone(args, strings.NewReader(input), &buf)
		var got, want toneplan.Result
		if json.Unmarshal(r.Data, &got) != nil || json.Unmarshal(buf.Bytes(), &want) != nil || r.IsError != (exit != 0) {
			t.Fatal(scan.Text(), buf.String())
		}
		if op == "stage" && exit == 0 {
			if got.Batch == "" || want.Batch == "" || got.Batch == want.Batch {
				t.Fatal("expected independent batches")
			}
			batches, err := toneplan.Batches()
			if err != nil || len(batches) != 2 || !reflect.DeepEqual(batches[0].Plans, batches[1].Plans) {
				t.Fatal(err, batches)
			}
			want.Batch = got.Batch
		} else if !bytes.Equal(buf.Bytes(), r.Data) {
			t.Fatal(buf.String(), string(r.Data))
		}
		if !reflect.DeepEqual(got, want) {
			t.Fatal(got, want)
		}
		return got
	}
	// Even a syntactically valid NAM may contain private metadata.
	model := filepath.Join(dir, "test.nam")
	raw, err := os.ReadFile(model)
	if err != nil {
		t.Fatal(err)
	}
	meta := []byte(`{"metadata":{"name":"/private_key","modeled_by":"Bearer private_key","license":"https://private_key","source":"https://tone3000.com/tones/x?token=private_key","tags":["/private_key"]},`)
	if err := os.WriteFile(model, append(meta, raw[1:]...), 0600); err != nil {
		t.Fatal(err)
	}
	a := compare("search", `{"kind":"nam"}`)
	if a.Count != 1 || a.Assets[0].Role != "要確認" {
		t.Fatal(a)
	}
	ref := a.Assets[0].Ref
	ref.Role = "amp_cab"
	b := toneplan.PlanSpec{Version: 1, Amp: ref}
	low, high := b, b
	low.Bass = -2
	high.Treble = -2
	request, err := json.Marshal(map[string]any{"plans": []toneplan.PlanSpec{b, low, high}})
	if err != nil {
		t.Fatal(err)
	}
	plans := compare("plan", string(request))
	if len(plans.Plans) != 3 || plans.Plans[0].Reason != "基準" || len(plans.Plans[0].Warnings) != 1 || plans.Plans[0].Warnings[0] != "収録用途は申告値。音量と音質は別に確認してください" {
		t.Fatal(plans)
	}
	data, err := json.Marshal(plans)
	if err != nil || plans.Count != 3 {
		t.Fatal(plans, err)
	}
	if r := compare("evaluate", string(data)); r.Count != 3 || r.Batch != "" || len(r.Measurements) != 3 {
		t.Fatal(r)
	}
	if files, err := os.ReadDir(os.Getenv("XDG_CACHE_HOME")); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
	base, err := json.Marshal(plans.Plans[1])
	if err != nil {
		t.Fatal(err)
	}
	edit := fmt.Sprintf(`{"base":%s,"field":"middle_db","deltas_db":[1,2]}`, base)
	refined := compare("refine", edit)
	if refined.Count != 3 || !reflect.DeepEqual(refined.Plans[0], plans.Plans[1]) {
		t.Fatal(refined)
	}
	next, err := json.Marshal(refined)
	if err != nil {
		t.Fatal(err)
	}
	if r := compare("evaluate", string(next)); r.Count != 3 || r.Measurements[0].Left == r.Measurements[1].Left {
		t.Fatal(r)
	}
	// A valid individual plan can still be unrelated to the selected control.
	for _, bad := range []string{
		strings.Replace(string(next), `"bass_db":-2`, `"bass_db":-1`, 1),
		strings.Replace(string(next), `"bass_db":-2`, `"bass_db":-3`, 2),
	} {
		for _, op := range []string{"evaluate", "stage"} {
			if r := compare(op, bad); r.Code != "invalid_request" || r.Batch != "" || r.Count != 0 {
				t.Fatal("accepted a changed control", op, r.Code)
			}
		}
	}
	staged := compare("stage", string(next))
	again := fmt.Sprintf(`{"batch":%q,"stage_slot":2,"field":"treble_db","deltas_db":[-1]}`, staged.Batch)
	round := compare("refine", again)
	if round.Count != 2 || !reflect.DeepEqual(round.Plans[0], refined.Plans[1]) {
		t.Fatal(round)
	}
	direct, err := json.Marshal(toneplan.Refinement{Base: &refined.Plans[1], Field: "treble_db", Deltas: []int{-1}})
	if err != nil {
		t.Fatal(err)
	}
	if r := compare("refine", string(direct)); !reflect.DeepEqual(r, round) {
		t.Fatal("batch and direct refinement differ", r, round)
	}
	second, err := json.Marshal(round)
	if err != nil {
		t.Fatal(err)
	}
	if r := compare("evaluate", string(second)); r.Code != "ok" || len(r.Measurements) != 2 {
		t.Fatal(r)
	}
	if r := compare("refine", strings.Replace(again, staged.Batch, "/private_key", 1)); r.Code != "invalid_request" {
		t.Fatal(r)
	}
	for _, bad := range []string{
		strings.Replace(edit, "middle_db", "private_key", 1),
		strings.Replace(edit, "[1,2]", "[1,null]", 1),
		strings.Replace(edit, "[1,2]", "[1,1]", 1),
		strings.Replace(edit, `"base":`, `"stage_slot":2,"base":`, 1),
		strings.Replace(again, `"stage_slot":2`, `"stage_slot":0`, 1),
		strings.Replace(edit, `"base":{`, `"base":{"file":"/private_key",`, 1),
	} {
		if r := compare("refine", bad); r.Code != "invalid_request" {
			t.Fatal(r)
		}
	}
	queue := filepath.Join(os.Getenv("XDG_CACHE_HOME"), "fretty-tone")
	if err := os.Chmod(queue, 0755); err != nil {
		t.Fatal(err)
	}
	if r := compare("refine", again); r.Code != "base_unavailable" {
		t.Fatal(r)
	}
	if r := compare("stage", string(data)); r.Code != "handoff_failed" || r.Batch != "" {
		t.Fatal(r)
	}
	if err := os.Chmod(queue, 0700); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{
		"null", "[]", `{"query":"` + strings.Repeat("x", toneplan.MaxJSON) + `"}`, `{"query":null}`,
		`{"path":"/private_key"}`, `{"url":"https://private_key"}`, `{"command":"private_key"}`,
		`{"input_device":"private_key"}`, `{"rig":{"blocks":[]}}`, `{"stage":true}`, `{"output":"private_key"}`,
	} {
		for _, op := range []string{"search", "plan", "refine", "evaluate", "stage"} {
			if r := compare(op, bad); r.Code != "invalid_request" {
				t.Fatal(r)
			}
		}
	}
	if r := compare("search", `{"query":"absent"}`); r.Count != 0 || len(r.Hints) == 0 {
		t.Fatal(r)
	}
	if bad := compare("plan", strings.Replace(string(request), `"bass_db":-2`, `"bass_db":null`, 1)); bad.Code != "invalid_request" {
		t.Fatal(bad)
	}
	if bad := compare("plan", strings.Replace(string(request), `"role":"amp_cab"`, `"role":"要確認"`, 1)); bad.Code != "role_confirmation_required" {
		t.Fatal(bad)
	}
	if bad := compare("plan", strings.Replace(string(request), `"bass_db":-2`, `"file":"/private_key"`, 1)); bad.Code != "invalid_request" {
		t.Fatal(bad)
	}
	if err := os.WriteFile(filepath.Join(dir, "test.nam"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := compare("refine", again); r.Code != "asset_missing_or_changed" {
		t.Fatal(r)
	}
	if r := compare("evaluate", string(data)); r.Code != "asset_missing_or_changed" {
		t.Fatal(r)
	}
	if r := compare("stage", string(data)); r.Code != "asset_missing_or_changed" {
		t.Fatal(r)
	}
	if batches, err := toneplan.Batches(); err != nil || len(batches) != 2 {
		t.Fatal("rejected tools wrote to cache", err)
	}
	configPath := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), "fretty", "config.toml")
	original, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("invalid = private_key"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := compare("search", "{}"); r.Code != "config_error" {
		t.Fatal(r)
	}
	badDir := filepath.Join(t.TempDir(), "private_key")
	if err := os.WriteFile(badDir, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, bytes.Replace(original, []byte(dir), []byte(badDir), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if r := compare("search", "{}"); r.Code != "library_error" {
		t.Fatal(r)
	}
	link := filepath.Join(t.TempDir(), "private_key")
	if err := os.Symlink(filepath.Dir(dir), link); err != nil {
		t.Fatal(err)
	}
	indirect := filepath.Join(link, filepath.Base(dir))
	if err := os.WriteFile(model, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, bytes.Replace(original, []byte(dir), []byte(indirect), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if r := compare("search", "{}"); r.Code != "library_error" || len(r.Assets) != 0 {
		t.Fatal(r)
	}
	w.Close()
	if scan.Scan() || scan.Err() != nil {
		t.Fatal(scan.Text(), scan.Err())
	}
}

func TestMCPFlags(t *testing.T) {
	for _, args := range [][]string{{"mcp"}, {"mcp", "--http"}, {"mcp", "--stdio", "--file", "/private_key"}, {"mcp", "--stdio", "--import"}} {
		var out, err bytes.Buffer
		if run(args, &out, &err) != 2 || out.Len() != 0 || strings.Contains(err.String(), "private_key") {
			t.Fatal(args, out.String(), err.String())
		}
	}
}
