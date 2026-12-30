package tonemcp

import (
	"bufio"
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/toneplan"
)

func TestGuitarPermission(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_DATA_HOME", dir)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	for _, name := range []string{"Private Other", "My Strat"} {
		if err := toneplan.ChangeGuitar("set", toneplan.Guitar{Name: name}); err != nil {
			t.Fatal(err)
		}
	}
	for _, opts := range []Options{{DI: true}, {Guitar: true}, {Profile: true, DI: true, Stage: true}, {Guitar: true, DI: true, Songs: true}, {}} {
		in, host := io.Pipe()
		out, reply := io.Pipe()
		defer host.Close()
		defer out.Close()
		go func() { reply.CloseWithError(ServeWithOptions(in, reply, opts)) }()
		scan := bufio.NewScanner(out)
		send := func(line string) string {
			t.Helper()
			fmt.Fprintln(host, line)
			if !scan.Scan() || strings.Contains(scan.Text(), dir) || strings.Contains(scan.Text(), "Private Other") {
				t.Fatal("bad reply", scan.Err())
			}
			return scan.Text()
		}
		instructions := send(initLine)
		fmt.Fprintln(host, readyLine)
		for _, msg := range []string{instructions, send(listLine), send(`{"jsonrpc":"2.0","id":3,"method":"prompts/get","params":{"name":"first-tone"}}`), send(`{"jsonrpc":"2.0","id":4,"method":"prompts/get","params":{"name":"my-guitar-tone"}}`)} {
			if strings.Contains(msg, "tone_guitar") != opts.Guitar || strings.Contains(msg, "My Strat") {
				t.Fatal("discovery", msg[:min(200, len(msg))])
			}
		}
		call := func(args string) string {
			return send(`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"tone_guitar","arguments":` + args + `}}`)
		}
		ranked := send(`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"tone_recommend","arguments":{"target":{"style":"clean"},"guitar_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ"}}}`)
		want := "invalid_request"
		if opts.Guitar {
			want = "guitar_changed"
		}
		if !strings.Contains(ranked, want) || strings.Contains(ranked, "My Strat") {
			t.Fatal(ranked)
		}
		take := send(`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"tone_recommend","arguments":{"target":{"style":"clean"},"selection_id":"ABCDEFGHIJKLMNOPQRSTUVWXYZ"}}}`)
		want = "invalid_request"
		if opts.DI {
			want = "di_not_selected"
		}
		if !strings.Contains(take, want) {
			t.Fatal(take)
		}
		r := call("{}")
		if !opts.Guitar {
			if !strings.Contains(r, "Unknown tool") || strings.Contains(r, "My Strat") {
				t.Fatal(r)
			}
			continue
		}
		if !strings.Contains(r, `"name":"My Strat"`) || !strings.Contains(r, `"guitar_id"`) {
			t.Fatal(r)
		}
		for _, bad := range []string{`{"name":"other"}`, `{"suggest":{}}`, `{"suggest":{"edit_id":"ABCDEFGHIJKL"}}`, `{"suggest":null}`} {
			if x := call(bad); !strings.Contains(x, "invalid_request") || strings.Contains(x, "My Strat") {
				t.Fatal(x)
			}
		}
	}
}
