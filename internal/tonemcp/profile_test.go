package tonemcp

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/library"
)

func TestProfilePermission(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	for range 3 {
		if _, err := library.SaveToneVote(library.ToneVote{-1, 0, 1, 0}); err != nil {
			t.Fatal(err)
		}
	}
	for _, opts := range []Options{{}, {Stage: true, DI: true}, {Profile: true}, {Stage: true, Profile: true, DI: true}} {
		in, host := io.Pipe()
		out, reply := io.Pipe()
		defer host.Close()
		defer out.Close()
		go func() { reply.CloseWithError(ServeWithOptions(in, reply, opts)) }()
		scan := bufio.NewScanner(out)
		send := func(line string) string {
			t.Helper()
			fmt.Fprintln(host, line)
			if !scan.Scan() || strings.Contains(scan.Text(), dir) || strings.Contains(scan.Text(), `"votes":`) {
				t.Fatal("bad reply", scan.Err())
			}
			return scan.Text()
		}
		send(initLine)
		fmt.Fprintln(host, readyLine)
		list := send(listLine)
		if strings.Contains(list, `"name":"tone_profile"`) != opts.Profile || strings.Contains(list, `"name":"tone_stage"`) != opts.Stage || strings.Contains(list, `"name":"tone_di_analyze"`) != opts.DI {
			t.Fatal("tools leaked")
		}
		prompt := send(`{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"my-tone-profile"}}`)
		if strings.Contains(prompt, "Use tone_profile") != opts.Profile || strings.Contains(prompt, "selection_id") != (opts.Profile && opts.DI) {
			t.Fatal(prompt)
		}
		result := send(`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"tone_profile","arguments":{}}}`)
		if !opts.Profile {
			if !strings.Contains(result, "Unknown tool") {
				t.Fatal(result)
			}
			continue
		}
		if !strings.Contains(result, `"choices":3`) || !strings.Contains(result, "bass_db -1") || strings.Contains(result, "batch") {
			t.Fatal(result)
		}
		test := send(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"tone_profile","arguments":{"suggest":{"edit_id":"ABCDEFGHIJKL","selection_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ"}}}}`)
		want := "invalid_request"
		if opts.DI {
			want = "edit_unavailable"
		}
		if !strings.Contains(test, want) || strings.Contains(test, "choices") {
			t.Fatal(test)
		}
		// The abbreviated target still goes through strict decoding and validation.
		for i, target := range []string{`{"style":"lead","unknown":true}`, `{"style":"lead","bass":"invalid"}`} {
			r := send(fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":"tone_profile","arguments":{"suggest":{"edit_id":"ABCDEFGHIJKL","target":%s}}}}`, 7+i, target))
			if !strings.Contains(r, "invalid_request") {
				t.Fatal(r)
			}
		}
		invalid := send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"tone_profile","arguments":{"clear":true}}}`)
		if !strings.Contains(invalid, "invalid_request") {
			t.Fatal(invalid)
		}
	}
}

func TestProfileSuggestionSchema(t *testing.T) {
	for _, di := range []bool{false, true} {
		var found bool
		for _, tool := range sessionTools(Options{Profile: true, DI: di}) {
			if tool.Name != "tone_profile" {
				continue
			}
			found = true
			suggest := tool.Input["properties"].(object)["suggest"].(object)
			props := suggest["properties"].(object)
			if (props["selection_id"] != nil) != di || props["target"] == nil || props["locked"] == nil || len(suggest["oneOf"].([]object)) != 3 || props["issues"] != nil {
				t.Fatal(suggest)
			}
		}
		if !found {
			t.Fatal("missing profile tool")
		}
	}
}
