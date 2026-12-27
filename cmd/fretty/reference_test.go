package main

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/tonemcp"
	"github.com/mopemope/fretty/internal/toneplan"
)

func TestReferenceCLIAndMCP(t *testing.T) {
	toneFixture(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	f, err := recording.New()
	if err != nil {
		t.Fatal(err)
	}
	// Opposed channels must retain their power.
	var buf []byte
	for i := range recording.Rate / 2 {
		x := float32(.1)
		if i%100 < 50 {
			x = -x
		}
		for _, v := range []float32{x, -x} {
			buf = binary.NativeEndian.AppendUint32(buf, math.Float32bits(v))
		}
	}
	if err := f.WriteBlock(buf); err != nil {
		t.Fatal(err)
	}
	path, err := f.Finish(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	a := toneplan.Execute(t.Context(), "search", []byte("{}")).Assets[0]
	input := fmt.Sprintf(`{"base":{"version":1,"amp":{"id":%q,"sha256":%q,"role":"amp_cab"}}}`, a.ID, a.SHA)
	call := func(raw string, flags ...string) toneplan.Result {
		t.Helper()
		var out bytes.Buffer
		code := runTone(append([]string{"match", "--json"}, flags...), strings.NewReader(raw), &out)
		var r toneplan.Result
		if json.Unmarshal(out.Bytes(), &r) != nil || strings.Contains(out.String(), filepath.Base(path)) || (code == 0) != (r.Code == "ok") || r.Batch != "" {
			t.Fatal(out.String())
		}
		return r
	}
	r := call(input, "--reference", path)
	if r.Code != "ok" || r.Match == nil || r.Match.Reference == nil || r.Match.Reference.Channels != 2 || r.Match.Reference.Input != "synthetic" || r.PlanResult == nil {
		t.Fatal(r)
	}
	payload, err := json.Marshal(r.PlanResult)
	if err != nil || toneplan.Execute(t.Context(), "evaluate", payload).Code != "ok" {
		t.Fatal(string(payload), err)
	}
	bad := `{"path":"secret",` + input[1:]
	if call(bad, "--reference", path).Code != "invalid_request" || call(input, "--reference", path, "--dry", path).Code != "invalid_reference_audio" || call(input, "--reference", path, "--stage").Code != "invalid_request" {
		t.Fatal("invalid CLI options accepted")
	}

	ref, err := toneplan.LoadReference(path, "")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if call(input, "--reference", path).Code != "invalid_reference_audio" {
		t.Fatal("missing WAV")
	}
	var log bytes.Buffer
	if run([]string{"mcp", "--stdio", "--reference", path}, io.Discard, &log) != 1 || strings.Contains(log.String(), filepath.Base(path)) {
		t.Fatal(log.String())
	}
	for _, enabled := range []bool{false, true} {
		opts := tonemcp.Options{Stage: true, DI: true, Profile: true}
		if enabled {
			opts.Reference = ref
		}
		in, w := io.Pipe()
		out, reply := io.Pipe()
		defer w.Close()
		defer out.Close()
		go func() { reply.CloseWithError(tonemcp.ServeWithOptions(in, reply, opts)) }()
		scan := bufio.NewScanner(out)
		id := 0
		send := func(method, args string) string {
			t.Helper()
			id++
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`+"\n", id, method, args)
			if !scan.Scan() || strings.Contains(scan.Text(), filepath.Base(path)) {
				t.Fatal(scan.Err())
			}
			return scan.Text()
		}
		send("initialize", `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}`)
		fmt.Fprintln(w, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
		if strings.Contains(send("tools/list", "{}"), "tone_match_wav") != enabled {
			t.Fatal("tool visibility")
		}
		match := func(data string) string { return send("tools/call", `{"name":"tone_match_wav","arguments":`+data+"}") }
		line := match(input)
		if !enabled {
			if !strings.Contains(line, "Unknown tool") {
				t.Fatal(line)
			}
			continue
		}
		if !strings.Contains(line, "reference_wav") || strings.Contains(line, "batch") || !strings.Contains(match(bad), "invalid_request") {
			t.Fatal(line)
		}
	}
}

func TestSwitchReferenceMCP(t *testing.T) {
	dir := toneFixture(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	makeWAV := func(frames int) string {
		f, err := recording.NewDI()
		if err != nil {
			t.Fatal(err)
		}
		var buf []byte
		for i := range frames {
			x := float32(.05 * math.Sin(float64(i)*.08))
			buf = binary.NativeEndian.AppendUint32(buf, math.Float32bits(x))
		}
		if err := f.WriteBlock(buf); err != nil {
			t.Fatal(err)
		}
		path, err := f.Finish(nil, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		return path
	}
	first, second, dry := makeWAV(48000), makeWAV(24000), makeWAV(24000)
	for _, flags := range [][]string{{"--allow-reference", "--reference", first}, {"--reference", first, "--allow-reference"}, {"--allow-reference", "--allow-reference"}} {
		if code := run(append([]string{"mcp", "--stdio"}, flags...), io.Discard, io.Discard); code != 2 {
			t.Fatal(flags, code)
		}
	}
	if err := recording.SelectDI(dry); err != nil {
		t.Fatal(err)
	}
	amp := toneplan.Execute(t.Context(), "search", []byte("{}")).Assets[0].Ref
	amp.Role = "amp_cab"
	base := toneplan.PlanSpec{Version: 1, Amp: amp}
	for _, allow := range []bool{false, true} {
		in, w := io.Pipe()
		out, reply := io.Pipe()
		defer w.Close()
		defer out.Close()
		go func() {
			reply.CloseWithError(tonemcp.ServeWithOptions(in, reply, tonemcp.Options{SelectedReference: true, DI: allow}))
		}()
		scan := bufio.NewScanner(out)
		id := 0
		send := func(method string, params any) string {
			t.Helper()
			id++
			payload, err := json.Marshal(params)
			if err != nil {
				t.Fatal(err)
			}
			fmt.Fprintf(w, `{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`+"\n", id, method, payload)
			if !scan.Scan() {
				t.Fatal(scan.Err())
			}
			line := scan.Text()
			for _, s := range []string{dir, filepath.Dir(first), filepath.Base(first), filepath.Base(second), filepath.Base(dry), "secret.wav"} {
				if strings.Contains(line, s) {
					t.Fatal("path disclosure")
				}
			}
			return line
		}
		send("initialize", map[string]any{"protocolVersion": "2025-11-25", "clientInfo": map[string]string{"name": "test", "version": "1"}, "capabilities": struct{}{}})
		fmt.Fprintln(w, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
		if line := send("prompts/get", map[string]string{"name": "match-wav"}); !strings.Contains(line, "tone_reference") || strings.Contains(line, "tone_di_analyze") != allow {
			t.Fatal(line)
		}
		if list := send("tools/list", struct{}{}); !strings.Contains(list, "tone_match_wav") || !strings.Contains(list, "tone_reference") || strings.Contains(list, "selection_id") != allow {
			t.Fatal("tool scope")
		}
		call := func(name string, args any) toneplan.Result {
			t.Helper()
			var response struct {
				Result struct {
					Data toneplan.Result `json:"structuredContent"`
				} `json:"result"`
			}
			line := send("tools/call", map[string]any{"name": name, "arguments": args})
			if err := json.Unmarshal([]byte(line), &response); err != nil || response.Result.Data.Code == "" {
				t.Fatal(err, line)
			}
			return response.Result.Data
		}
		status := func() toneplan.Result { return call("tone_reference", struct{}{}) }
		if r := status(); r.Code != "reference_not_selected" {
			t.Fatal(r)
		}
		if r := call("tone_reference", map[string]string{"path": "secret.wav"}); r.Code != "invalid_request" {
			t.Fatal(r)
		}
		choose := func(path string) string {
			t.Helper()
			var msg bytes.Buffer
			if run([]string{"tone", "select-reference", path}, &msg, &msg) != 0 || strings.Contains(msg.String(), path) {
				t.Fatal(msg.String())
			}
			current := status()
			if current.Reference == nil || current.Reference.ID == "" {
				t.Fatal(current)
			}
			return current.Reference.ID
		}
		old := choose(first)
		args := map[string]any{"base": base, "reference_id": old, "start_ms": 250, "end_ms": 750}
		if r := call("tone_match_wav", args); r.Match == nil || r.Match.Reference.ID != old || r.Match.Reference.Seconds != .5 {
			t.Fatal(r)
		}
		newer := choose(second)
		if r := call("tone_match_wav", args); r.Code != "reference_changed" || r.Match != nil {
			t.Fatal(r)
		}
		args = map[string]any{"base": base, "reference_id": newer, "selection_id": "ABCDEFGHIJKLMNOPQRSTUVWXYZ"}
		if allow {
			selected := call("tone_di_analyze", struct{}{})
			if selected.DI == nil {
				t.Fatal(selected)
			}
			args["selection_id"] = selected.DI.ID
		}
		r := call("tone_match_wav", args)
		if allow {
			if r.Match == nil || r.Match.Reference.Input != "selected_di" || r.DI == nil || r.Batch != "" {
				t.Fatal(r)
			}
		} else if r.Code != "invalid_request" {
			t.Fatal(r)
		}
		if run([]string{"tone", "clear-reference"}, io.Discard, io.Discard) != 0 || status().Code != "reference_not_selected" {
			t.Fatal("revoke failed")
		}
	}
}
