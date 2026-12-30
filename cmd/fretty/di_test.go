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

func TestSelectDIRequiresVisibleChoices(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	w, err := recording.NewDI()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.WriteBlock(make([]byte, 4)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Finish(nil, nil, nil); err != nil {
		t.Fatal(err)
	}
	in := strings.NewReader("1\n")
	r, out := io.Pipe()
	r.Close()
	defer out.Close()
	if err := selectDI(in, out); err != io.ErrClosedPipe || in.Len() != 2 {
		t.Error("read choice after failed output", err, in.Len())
	}
	if _, _, err := recording.SelectedDI(""); err != recording.DINone {
		t.Fatal("changed selection", err)
	}
}

func TestSelectDIRejectsRedirectedOutput(t *testing.T) {
	tty, err := os.OpenFile("/dev/ptmx", os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()
	old := os.Stdin
	os.Stdin = tty
	defer func() { os.Stdin = old }()
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	out, err := os.CreateTemp(t.TempDir(), "redirected")
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	if err := chooseDI(out); err == nil || !strings.Contains(err.Error(), "stdout") {
		t.Fatal(err)
	}
}

func TestDIMCP(t *testing.T) {
	dir := toneFixture(t)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	w, err := recording.NewDI()
	if err != nil {
		t.Fatal(err)
	}
	var data []byte
	for i := range 2 * recording.Rate {
		x := float32(.02)
		if i%100 < 50 {
			x *= -1
		}
		if i >= recording.Rate {
			x *= 5
		}
		data = binary.NativeEndian.AppendUint32(data, math.Float32bits(x))
	}
	if err := w.WriteBlock(data); err != nil {
		t.Fatal(err)
	}
	file, err := w.Finish(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := selectDI(strings.NewReader("1\n"), io.Discard); err != nil {
		t.Fatal(err)
	}
	for _, allow := range []bool{false, true} {
		in, host := io.Pipe()
		out, reply := io.Pipe()
		defer host.Close()
		defer out.Close()
		go func() { reply.CloseWithError(tonemcp.ServeWithOptions(in, reply, tonemcp.Options{DI: allow})) }()
		scan := bufio.NewScanner(out)
		id := 0
		send := func(method, args string) string {
			t.Helper()
			id++
			fmt.Fprintf(host, `{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`+"\n", id, method, args)
			if !scan.Scan() || strings.Contains(scan.Text(), dir) || strings.Contains(scan.Text(), filepath.Base(file)) || strings.Contains(scan.Text(), filepath.Dir(file)) {
				t.Fatal(scan.Err(), "bad response")
			}
			return scan.Text()
		}
		send("initialize", `{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}`)
		fmt.Fprintln(host, `{"jsonrpc":"2.0","method":"notifications/initialized"}`)
		if strings.Contains(send("prompts/get", `{"name":"my-playing-tone"}`), "tone_di_analyze") != allow {
			t.Fatal("prompt access")
		}
		if strings.Contains(send("prompts/list", "{}"), "my-playing-tone") != allow {
			t.Fatal("prompt scope")
		}
		list := send("tools/list", "{}")
		if strings.Contains(list, "tone_di_match") != allow || strings.Contains(list, "tone_di_evaluate") != allow {
			t.Fatal("tool scope")
		}
		if strings.Contains(send("prompts/get", `{"name":"after-playing"}`), "di.selection_id") != allow {
			t.Fatal("feedback prompt access")
		}
		search := toneplan.Execute(t.Context(), "search", []byte("{}"))
		a := search.Assets[0]
		amp := fmt.Sprintf(`{"id":%q,"sha256":%q,"role":"amp_cab"}`, a.ID, a.SHA)
		selected, _, err := recording.SelectedDI("")
		if err != nil {
			t.Fatal(err)
		}
		feedback := fmt.Sprintf(`{"name":"tone_feedback","arguments":{"selection_id":%q,"base":{"version":1,"amp":%s},"issues":["harsh"]}}`, selected, amp)
		if got := send("tools/call", feedback); strings.Contains(got, "selected_di") != allow || strings.Contains(got, "plan_result") != allow || strings.Contains(got, "invalid_request") == allow {
			t.Fatal(got)
		}
		synthetic := strings.Replace(feedback, `"selection_id":"`+selected+`",`, "", 1)
		if got := send("tools/call", synthetic); !strings.Contains(got, "plan_result") || strings.Contains(got, "selected_di") {
			t.Fatal(got)
		}
		analyze := `{"name":"tone_di_analyze","arguments":{}}`
		line := send("tools/call", analyze)
		if !allow {
			if !strings.Contains(line, "Unknown tool") {
				t.Fatal(line)
			}
			continue
		}
		var resp struct {
			Result struct {
				R toneplan.Result `json:"structuredContent"`
			} `json:"result"`
		}
		if err := json.Unmarshal([]byte(line), &resp); err != nil || resp.Result.R.DI == nil || resp.Result.R.DI.Contrast == nil {
			t.Fatal(line)
		}
		args := fmt.Sprintf(`{"name":"tone_di_evaluate","arguments":{"selection_id":%q,"mode":"settings","plans":[{"version":1,"amp":{"id":%q,"sha256":%q,"role":"amp_cab"}},{"version":1,"amp":{"id":%q,"sha256":%q,"role":"amp_cab"},"bass_db":-1}]}}`, resp.Result.R.DI.ID, a.ID, a.SHA, a.ID, a.SHA)
		matchArgs := fmt.Sprintf(`{"selection_id":%q,"base":{"version":1,"amp":%s},"target":{"version":1,"amp":%s,"bass_db":3}}`, resp.Result.R.DI.ID, amp, amp)
		match := `{"name":"tone_di_match","arguments":` + matchArgs + "}"
		if line := send("tools/call", match); !strings.Contains(line, "distance_db") || !strings.Contains(line, "selected_di") || strings.Contains(line, "batch") {
			t.Fatal(line)
		}
		for _, op := range []string{"di_match", "match"} {
			if r := toneplan.Execute(t.Context(), op, []byte(matchArgs)); r.Code != "invalid_request" {
				t.Fatal(r)
			}
		}
		line = send("tools/call", args)
		if !strings.Contains(line, "vs_reference") || !strings.Contains(line, "low_balance_db") || strings.Contains(line, "batch") {
			t.Fatal(line)
		}
		if !strings.Contains(send("tools/call", `{"name":"tone_di_analyze","arguments":{"path":"x"}}`), "invalid_request") {
			t.Fatal("accepted path")
		}
		if err := recording.ClearDI(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(send("tools/call", feedback), "di_not_selected") || !strings.Contains(send("tools/call", match), "di_not_selected") || !strings.Contains(send("tools/call", args), "di_not_selected") {
			t.Fatal("revocation failed")
		}
	}
	if runTone([]string{"di_analyze", "--json"}, strings.NewReader("{}"), &bytes.Buffer{}) == 0 {
		t.Fatal("CLI bypass")
	}
}
