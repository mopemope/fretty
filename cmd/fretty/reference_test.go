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
