package tonemcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/toneplan"
)

const initLine = `{"jsonrpc":"2.0","id":"init","method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`
const readyLine = `{"jsonrpc":"2.0","method":"notifications/initialized"}`
const listLine = `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`

func TestDIRevokedBeforeDelivery(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	var out bytes.Buffer
	s := session{out: &out, options: Options{DI: true}}
	pending := toneplan.Result{Version: 1, Code: "ok", DI: &toneplan.DIReport{ID: "stale"}, Measurements: []toneplan.Measurement{{Code: "ok"}}}
	if err := s.toolReply(1, pending); err != nil || !strings.Contains(out.String(), "di_not_selected") || strings.Contains(out.String(), "stale") || strings.Contains(out.String(), "measurements") {
		t.Fatal(out.String(), err)
	}
}

func TestBoundary(t *testing.T) {
	for _, stage := range []bool{false, true} {
		input := []string{
			listLine, initLine, listLine, readyLine, listLine,
			`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"tone_import","arguments":{"path":"/secret"}}}`,
			`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"tone_search","command":"secret"}}`,
			`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"tone_search","arguments":{"query":"a","query":"secret"}}}`,
			`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"tone_search","arguments":{"query":"` + strings.Repeat("x", toneplan.MaxJSON) + `"}}}`,
			`{"jsonrpc":"2.0","id":7,"method":"play"}`,
			`{"jsonrpc":"2.0","method":"tools/call","params":{"name":"tone_stage"}}`,
			`{"jsonrpc":"2.0","id":8,"method":"ping"}`,
		}
		if !stage {
			input = append(input, `{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"tone_stage","arguments":{}}}`)
		}
		var out bytes.Buffer
		if err := serve(io.NopCloser(strings.NewReader(strings.Join(input, "\n"))), &out, stage, func(context.Context, string, []byte) toneplan.Result {
			t.Error("forbidden dispatch")
			return toneplan.Result{}
		}); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "secret") {
			t.Fatal("private input reflected")
		}
		lines := strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
		if len(lines) != len(input)-2 {
			t.Fatal(out.String())
		}
		for i, line := range lines {
			var r struct {
				Version string `json:"jsonrpc"`
				Error   *struct {
					Code int `json:"code"`
				} `json:"error"`
				Result struct {
					Tools   []tool `json:"tools"`
					Version string `json:"protocolVersion"`
				} `json:"result"`
			}
			if err := json.Unmarshal([]byte(line), &r); err != nil || r.Version != "2.0" {
				t.Fatal(line, err)
			}
			switch i {
			case 1:
				if r.Result.Version != "2025-11-25" {
					t.Fatal(line)
				}
			case 3:
				want := []string{"tone_search", "tone_plan", "tone_fx", "tone_refine", "tone_evaluate", "tone_discover", "tone_downloads", "tone_guide", "tone_shape", "tone_history", "tone_compare", "tone_similar", "tone_match", "tone_target", "tone_recommend", "tone_feedback"}
				if stage {
					want = append(want, "tone_stage", "tone_prepare")
				}
				if len(r.Result.Tools) != len(want) {
					t.Fatal(line)
				}
				for j, tool := range r.Result.Tools {
					if tool.Name != "tone_prepare" && tool.Name != "tone_stage" && (tool.Annotations["readOnlyHint"] != true || tool.Annotations["openWorldHint"] != false) {
						t.Fatal(tool)
					}
					if tool.Name == "tone_guide" || tool.Name == "tone_prepare" {
						if !reflect.DeepEqual(tool.Input["properties"].(object)["target"], r.Result.Tools[slices.Index(want, "tone_target")].Input) {
							t.Fatal("missing target schema", tool.Name)
						}
					}
					if tool.Name == "tone_guide" {
						condition := object{"required": []any{"cab"}}
						head := tool.Input["then"].(object)
						amp := head["properties"].(object)["amp"].(object)
						roles := amp["properties"].(object)["role"].(object)["enum"]
						if !reflect.DeepEqual(tool.Input["if"], condition) || !reflect.DeepEqual(head["required"], []any{"amp"}) ||
							!reflect.DeepEqual(amp["required"], []any{"id", "sha256", "role"}) || !reflect.DeepEqual(roles, []any{"amp_head"}) {
							t.Fatal(tool)
						}
					}
					if tool.Name == "tone_feedback" || tool.Name == "tone_fx" || tool.Name == "tone_refine" || tool.Name == "tone_shape" || tool.Name == "tone_compare" {
						selector := tool.Input
						if tool.Name == "tone_compare" {
							selector = tool.Input["properties"].(object)["picks"].(object)["items"].(object)
						}
						wantChoices := []any{
							object{"required": []any{"base"}, "properties": object{"batch": false, "stage_slot": false}},
							object{"required": []any{"batch", "stage_slot"}, "properties": object{"base": false}},
						}
						if tool.Name == "tone_feedback" {
							for _, choice := range wantChoices {
								choice.(object)["properties"].(object)["edit_id"] = false
							}
							wantChoices = append(wantChoices, object{"required": []any{"edit_id"}, "properties": object{"base": false, "batch": false, "stage_slot": false}})
						}
						if !reflect.DeepEqual(selector["oneOf"], wantChoices) {
							t.Fatal(tool)
						}
					}
					if tool.Name != want[j] || tool.Input["additionalProperties"] != false || tool.Input["type"] != "object" {
						t.Fatal(tool)
					}
				}
			case 7:
				if !strings.Contains(line, `"code":"invalid_request"`) || !strings.Contains(line, `"isError":true`) {
					t.Fatal(line)
				}
			case 9:
				if r.Error != nil {
					t.Fatal(line)
				}
			default:
				if r.Error == nil || r.Error.Code >= 0 {
					t.Fatal(i, line)
				}
			}
		}
	}
}

// Encoded map keys must not change order between replies or sessions.
func TestDeterministicReplies(t *testing.T) {
	input := strings.Join([]string{initLine, readyLine, listLine, `{"jsonrpc":"2.0","id":8,"method":"ping"}`, `{"jsonrpc":"2.0","id":9,"method":"play"}`}, "\n")
	var first string
	for i := range 20 {
		var out bytes.Buffer
		if err := serve(io.NopCloser(strings.NewReader(input)), &out, false, func(context.Context, string, []byte) toneplan.Result {
			t.Error("unexpected dispatch")
			return toneplan.Result{}
		}); err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = out.String()
		} else if out.String() != first {
			t.Fatalf("replies differ:\n%s\n%s", first, out.String())
		}
	}
}

func TestLineLimit(t *testing.T) {
	var out bytes.Buffer
	if err := Serve(io.NopCloser(strings.NewReader(strings.Repeat("x", maxLine+1))), &out, false); err == nil || out.Len() != 0 {
		t.Fatal(err, out.String())
	}
}

func TestShutdown(t *testing.T) {
	testShutdown(t, "tone_stage", "stage")
}

func TestShutdownPrepare(t *testing.T)  { testShutdown(t, "tone_prepare", "prepare") }
func TestShutdownGuide(t *testing.T)    { testShutdown(t, "tone_guide", "guide") }
func TestShutdownShape(t *testing.T)    { testShutdown(t, "tone_shape", "shape") }
func TestShutdownSimilar(t *testing.T)  { testShutdown(t, "tone_similar", "similar") }
func TestShutdownFeedback(t *testing.T) { testShutdown(t, "tone_feedback", "feedback") }
func TestShutdownCompare(t *testing.T)  { testShutdown(t, "tone_compare", "compare") }

func TestShutdownRefine(t *testing.T) {
	testShutdown(t, "tone_refine", "refine")
}

func testShutdown(t *testing.T, tool, operation string) {
	for _, reason := range []string{"cancel", "eof"} {
		t.Run(reason, func(t *testing.T) {
			cache := t.TempDir()
			t.Setenv("XDG_CACHE_HOME", cache)
			r, w := io.Pipe()
			defer w.Close()
			started, stopped := make(chan struct{}), make(chan struct{})
			var out bytes.Buffer
			done := make(chan error, 1)
			go func() {
				done <- serve(r, &out, tool == "tone_stage" || tool == "tone_prepare", func(ctx context.Context, op string, _ []byte) toneplan.Result {
					if op != operation {
						t.Error(op)
					}
					close(started)
					<-ctx.Done()
					close(stopped)
					return toneplan.Result{Version: 1, Code: "ok", Plans: []toneplan.PlanSpec{{Version: 1}}, Measurements: []toneplan.Measurement{{Code: "ok"}}}
				})
			}()
			for _, line := range []string{initLine, readyLine, fmt.Sprintf(`{"jsonrpc":"2.0","id":42,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, tool)} {
				if _, err := fmt.Fprintln(w, line); err != nil {
					t.Fatal(err)
				}
			}
			select {
			case <-started:
			case <-time.After(3 * time.Second):
				t.Fatal("no worker")
			}
			for _, line := range []string{
				`{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"42"}}`,
				`{"jsonrpc":"2.0","id":43,"method":"tools/call","params":{"name":"tone_search"}}`,
				`{"jsonrpc":"2.0","id":44,"method":"ping"}`,
			} {
				if _, err := fmt.Fprintln(w, line); err != nil {
					t.Fatal(err)
				}
			}
			if reason == "cancel" {
				fmt.Fprintln(w, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":42}}`)
			} else {
				w.Close()
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("session hung")
			}
			select {
			case <-stopped:
			case <-time.After(3 * time.Second):
				t.Fatal("worker still active")
			}
			if strings.Count(out.String(), "\n") != 3 || !strings.Contains(out.String(), "Busy") || !strings.Contains(out.String(), `"id":44`) {
				t.Fatal(out.String())
			}
			if entries, err := os.ReadDir(cache); err != nil || len(entries) != 0 {
				t.Fatal(entries, err)
			}
		})
	}
}

func TestNoConfigLeak(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CONFIG_DIRS", dir)
	r, w := io.Pipe()
	out, reply := io.Pipe()
	defer out.Close()
	go func() { reply.CloseWithError(Serve(r, reply, false)) }()
	go func() {
		fmt.Fprintln(w, initLine)
		fmt.Fprintln(w, readyLine)
		fmt.Fprintln(w, `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"tone_search","arguments":{}}}`)
	}()
	scan := bufio.NewScanner(out)
	if !scan.Scan() || !scan.Scan() || !strings.Contains(scan.Text(), "config_error") || strings.Contains(scan.Text(), dir) {
		t.Fatal(scan.Text(), scan.Err())
	}
	w.Close()
	if scan.Scan() || scan.Err() != nil {
		t.Fatal(scan.Text(), scan.Err())
	}
}

// Hold a ping reply until shutdown has been read and the worker has finished.
// A result queued after shutdown must never be published, even if both events
// are ready by the time stdout becomes writable.
func TestShutdownBeforeResult(t *testing.T) {
	for _, mode := range []string{"cancel", "eof"} {
		t.Run(mode, func(t *testing.T) {
			cache := t.TempDir()
			t.Setenv("XDG_CACHE_HOME", cache)
			synctest.Test(t, func(t *testing.T) {
				in, host := io.Pipe()
				out, server := io.Pipe()
				defer host.Close()
				defer out.Close()
				finish := make(chan struct{})
				go func() {
					err := serve(in, server, true, func(context.Context, string, []byte) toneplan.Result {
						<-finish
						return toneplan.Result{Version: 1, Code: "ok", Plans: []toneplan.PlanSpec{{Version: 1}}, Measurements: []toneplan.Measurement{{Code: "ok"}}}
					})
					server.CloseWithError(err)
				}()
				replies := bufio.NewScanner(out)
				fmt.Fprintln(host, initLine)
				if !replies.Scan() {
					t.Fatal(replies.Err())
				}
				fmt.Fprintln(host, readyLine)
				fmt.Fprintln(host, `{"jsonrpc":"2.0","id":"stage","method":"tools/call","params":{"name":"tone_stage","arguments":{}}}`)
				fmt.Fprintln(host, `{"jsonrpc":"2.0","id":8,"method":"ping"}`)
				synctest.Wait()
				if mode == "cancel" {
					fmt.Fprintln(host, `{"jsonrpc":"2.0","method":"notifications/cancelled","params":{"requestId":"stage","reason":"/private_key"}}`)
				} else {
					host.Close()
				}
				synctest.Wait()
				close(finish)
				synctest.Wait()
				if !replies.Scan() || !strings.Contains(replies.Text(), `"id":8`) {
					t.Fatal("missing ping reply")
				}
				if replies.Scan() || replies.Err() != nil {
					t.Fatal("reply after shutdown", replies.Err())
				}
			})
			if entries, err := os.ReadDir(cache); err != nil || len(entries) != 0 {
				t.Fatal("published after shutdown", err)
			}
		})
	}
}

func TestPromptDiscovery(t *testing.T) {
	doc, err := os.ReadFile("../../docs/tone.md")
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for _, key := range []string{"XDG_CONFIG_HOME", "XDG_CONFIG_DIRS", "XDG_CACHE_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, root)
	}
	for _, version := range []string{"2025-06-18", "2025-11-25"} {
		input := []string{strings.Replace(initLine, "2025-11-25", version, 1), readyLine,
			`{"jsonrpc":"2.0","id":2,"method":"prompts/list"}`,
			`{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"first-tone","arguments":{}}}`,
			`{"jsonrpc":"2.0","id":4,"method":"prompts/get","params":{"name":"refine-tone"}}`,
			`{"jsonrpc":"2.0","id":5,"method":"prompts/get","params":{"name":"compare-tones"}}`,
			`{"jsonrpc":"2.0","id":8,"method":"prompts/get","params":{"name":"similar-tones"}}`,
			`{"jsonrpc":"2.0","id":9,"method":"prompts/get","params":{"name":"match-tone"}}`,
			`{"jsonrpc":"2.0","id":10,"method":"prompts/get","params":{"name":"artist-tone"}}`,
			`{"jsonrpc":"2.0","id":11,"method":"prompts/get","params":{"name":"song-tone"}}`,
			`{"jsonrpc":"2.0","id":12,"method":"prompts/get","params":{"name":"after-playing"}}`,
			`{"jsonrpc":"2.0","id":6,"method":"prompts/get","params":{"name":"first-tone","arguments":{"query":"secret"}}}`,
			`{"jsonrpc":"2.0","id":7,"method":"prompts/get","params":{"name":"secret"}}`}
		var out bytes.Buffer
		if err := serve(io.NopCloser(strings.NewReader(strings.Join(input, "\n"))), &out, true, func(context.Context, string, []byte) toneplan.Result {
			t.Error("prompt executed a tool")
			return toneplan.Result{}
		}); err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		if len(lines) != len(input)-1 || !strings.Contains(lines[0], version) || !strings.Contains(lines[0], `"prompts":{}`) || !strings.Contains(lines[0], `"instructions":"`+instructions+`"`) || strings.Contains(out.String(), "secret") {
			t.Fatal(out.String())
		}
		for i, p := range prompts {
			var resp struct {
				Result struct {
					Messages []struct {
						Role    string `json:"role"`
						Content struct {
							Text string `json:"text"`
						} `json:"content"`
					} `json:"messages"`
				} `json:"result"`
			}
			if !strings.Contains(lines[1], p.Name) || json.Unmarshal([]byte(lines[2+i]), &resp) != nil || len(resp.Result.Messages) != 1 {
				t.Fatal(out.String())
			}
			m := resp.Result.Messages[0]
			if m.Role != "user" || m.Content.Text != p.text || !strings.HasSuffix(p.text, permissions) || !strings.Contains(string(doc), "> "+p.text+"\n") {
				t.Fatal(p.Name, "prompt and Markdown differ")
			}
		}
		for _, line := range lines[2+len(prompts):] {
			if !strings.Contains(line, "-32602") {
				t.Fatal(line)
			}
		}
		if files, err := os.ReadDir(root); err != nil || len(files) != 0 {
			t.Fatal(files, err)
		}
	}
}

func TestSimilarMCP(t *testing.T) {
	for _, key := range []string{"XDG_CONFIG_HOME", "XDG_CONFIG_DIRS", "XDG_CACHE_HOME"} {
		t.Setenv(key, t.TempDir())
	}
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(path, append([]byte("model_dir = '"+dir+"'\n"), cfg...), 0600); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	for i, name := range []string{"reference.nam", "candidate.nam", "another.nam"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(string(raw)+strings.Repeat(" ", i)), 0600); err != nil {
			t.Fatal(err)
		}
	}
	r := toneplan.Execute(t.Context(), "search", []byte(`{"query":"reference","kind":"nam"}`))
	if r.Count != 1 {
		t.Fatal(r)
	}
	a := r.Assets[0]
	in, host := io.Pipe()
	out, reply := io.Pipe()
	defer host.Close()
	defer out.Close()
	go func() { reply.CloseWithError(Serve(in, reply, false)) }()
	scan := bufio.NewScanner(out)
	fmt.Fprintln(host, initLine)
	if !scan.Scan() {
		t.Fatal(scan.Err())
	}
	fmt.Fprintln(host, readyLine)
	fmt.Fprintf(host, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"tone_similar","arguments":{"reference":{"id":%q,"sha256":%q},"goal":"tighter_responsive","limit":1}}}`+"\n", a.ID, a.SHA)
	var response struct {
		Result struct {
			Data toneplan.Result `json:"structuredContent"`
		} `json:"result"`
	}
	if !scan.Scan() || strings.Contains(scan.Text(), dir) || json.Unmarshal(scan.Bytes(), &response) != nil {
		t.Fatal(scan.Text(), scan.Err())
	}
	result := response.Result.Data
	v := result.Similarity
	if result.Count != 1 || v == nil || v.Total != 2 || len(v.Matches) != 1 || v.Goal != "tighter_responsive" || v.Matches[0].Distance <= 0 || v.Matches[0].Delta != (toneplan.Features{}) || result.Batch != "" || toneplan.LatestBatchID() != "" {
		t.Fatal(scan.Text())
	}
}

func TestDownloadTools(t *testing.T) {
	for _, stage := range []bool{false, true} {
		t.Run(fmt.Sprintf("stage=%t", stage), func(t *testing.T) {
			for _, key := range []string{"XDG_CONFIG_HOME", "XDG_CONFIG_DIRS", "XDG_CACHE_HOME", "XDG_DOWNLOAD_DIR"} {
				t.Setenv(key, t.TempDir())
			}
			if _, err := config.Init(); err != nil {
				t.Fatal(err)
			}
			dir := os.Getenv("XDG_DOWNLOAD_DIR")
			data, err := os.ReadFile("../nam/testdata/synthetic.nam")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "trial.nam"), data, 0600); err != nil {
				t.Fatal(err)
			}
			in, host := io.Pipe()
			out, reply := io.Pipe()
			defer host.Close()
			defer out.Close()
			go func() { reply.CloseWithError(Serve(in, reply, stage)) }()
			scan := bufio.NewScanner(out)
			fmt.Fprintln(host, initLine)
			if !scan.Scan() {
				t.Fatal(scan.Err())
			}
			fmt.Fprintln(host, readyLine)
			id := 0
			call := func(tool, args string) toneplan.Result {
				t.Helper()
				id++
				fmt.Fprintf(host, `{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"%s","arguments":%s}}`+"\n", id, tool, args)
				var response struct {
					Result struct {
						Data toneplan.Result `json:"structuredContent"`
					} `json:"result"`
					Error struct {
						Code int `json:"code"`
					} `json:"error"`
				}
				if !scan.Scan() || json.Unmarshal(scan.Bytes(), &response) != nil || strings.Contains(scan.Text(), dir) {
					t.Fatal(scan.Text(), scan.Err())
				}
				if tool == "tone_prepare" && !stage {
					if response.Error.Code != -32602 {
						t.Fatal(scan.Text())
					}
				} else if response.Result.Data.Code != "ok" {
					t.Fatal(scan.Text())
				}
				return response.Result.Data
			}
			if r := call("tone_discover", `{"query":"crunch"}`); !strings.Contains(r.Link, "q=crunch") {
				t.Fatal(r)
			}
			list := call("tone_downloads", "{}")
			if list.Count != 1 || list.Downloads[0].Amp == nil {
				t.Fatal(list)
			}
			a := list.Downloads[0].Amp
			args := fmt.Sprintf(`{"style":"metal","amp":{"id":%q,"sha256":%q,"role":"amp_cab"}}`, a.ID, a.SHA)
			guide := call("tone_guide", args)
			if guide.PlanResult == nil || guide.PlanResult.Plans[0].Variant != "Tight" || toneplan.LatestBatchID() != "" {
				t.Fatal(guide)
			}
			base, err := json.Marshal(guide.PlanResult.Plans[0])
			if err != nil {
				t.Fatal(err)
			}
			shaped := call("tone_shape", fmt.Sprintf(`{"base":%s,"goal":"warmer"}`, base))
			if shaped.Count != 3 || shaped.Plans[2].Amp.ID != a.ID || shaped.Batch != "" || toneplan.LatestBatchID() != "" {
				t.Fatal(shaped)
			}
			changed, err := json.Marshal(shaped.Plans[2])
			if err != nil {
				t.Fatal(err)
			}
			plans, err := json.Marshal(guide.PlanResult)
			if err != nil {
				t.Fatal(err)
			}
			evaluation := call("tone_evaluate", string(plans))
			preview := evaluation.Measurements[0].RigMatch
			if preview == nil || preview.Source != "synthetic" || preview.Before == nil || preview.After == nil || *preview.Before+preview.Trim != *preview.After || preview.AfterPeak > .708 {
				t.Fatal(preview)
			}
			pair := call("tone_compare", fmt.Sprintf(`{"picks":[{"base":%s},{"base":%s}]}`, changed, base))
			if pair.PlanResult == nil || pair.PlanResult.Plans[0].Amp.ID != a.ID || len(pair.Measurements) != 2 ||
				pair.Measurements[1].Relative.Reference != 1 || pair.Batch != "" || call("tone_history", "{}").Count != 0 {
				t.Fatal(pair)
			}
			r := call("tone_prepare", args)
			if (r.Batch != "") != stage || r.Batch != toneplan.LatestBatchID() || stage && len(r.Measurements) != 3 {
				t.Fatal(r)
			}
		})
	}
}

func TestReferencePromptArguments(t *testing.T) {
	for _, tc := range []struct{ name, args, want string }{
		{"artist-tone", `{"artist":"Example Band","era":"1990s"}`, "Example Band"},
		{"song-tone", `{"song":"空色時計","artist":"架空楽団","section":"ソロ"}`, "空色時計"},
		{"artist-tone", `{"song":"unknown"}`, ""},
		{"song-tone", `{"song":"/private"}`, ""},
		{"song-tone", `{"song":null}`, ""},
		{"song-tone", `{"song":123}`, ""},
		{"song-tone", `{"song":"title","stage":"yes"}`, ""},
	} {
		var out bytes.Buffer
		input := fmt.Sprintf("%s\n%s\n"+`{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":%q,"arguments":%s}}`, initLine, readyLine, tc.name, tc.args)
		if err := Serve(io.NopCloser(strings.NewReader(input)), &out, false); err != nil {
			t.Fatal(err)
		}
		line := strings.Split(out.String(), "\n")[1]
		if tc.want == "" {
			if !strings.Contains(line, "-32602") || strings.Contains(line, "private") {
				t.Fatal(line)
			}
		} else if !strings.Contains(line, tc.want) || !strings.Contains(line, "tone_recommend") || !strings.Contains(line, "heads and cabs") || !strings.Contains(line, "match.guide") || !strings.Contains(line, "fx_suggestion") || !strings.Contains(line, "tone_fx") || !strings.Contains(line, "--allow-stage") {
			t.Fatal(line)
		}
	}
}
