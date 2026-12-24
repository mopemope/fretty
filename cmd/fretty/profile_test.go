package main

import (
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/library"
)

func TestProfileCLI(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	call := func(command string, want int, contains string) {
		t.Helper()
		var out bytes.Buffer
		if code := run(strings.Fields(command), &out, io.Discard); code != want || !strings.Contains(out.String(), contains) {
			t.Fatal(command, code, out.String())
		}
	}
	call("profile show", 0, "0 blind choices")
	for range 3 {
		if _, err := library.SaveToneVote(library.ToneVote{-1, 0, 1, 0}); err != nil {
			t.Fatal(err)
		}
	}
	call("profile clear", 2, "")
	call("profile show", 0, "bass_db -1 dB")
	call("profile show --json", 0, `"choices":3`)
	call("profile undo", 0, "2 remaining")
	call("profile show", 0, "insufficient")
	call("profile clear --yes", 0, "cleared")
	call("profile undo", 1, "")
	call("profile show --json", 0, `"choices":0`)
	call("mcp --stdio --allow-profile --allow-profile", 2, "")
	call("help profile show", 0, "profile show")
}
