package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestGuitarCLI(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	call := func(want int, args ...string) string {
		t.Helper()
		var out, stderr bytes.Buffer
		if code := run(args, &out, &stderr); code != want {
			t.Fatal(args, code, out.String(), stderr.String())
		}
		return out.String()
	}
	call(0, "help", "guitar", "set")
	call(2, "mcp", "--stdio", "--allow-guitar", "--allow-guitar")
	call(0, "guitar", "set", "Fender Player Stratocaster", "--pickup", "single", "--position", "neck")
	call(0, "guitar", "set", "レスポール", "--output", "high")
	call(2, "guitar", "set", "bad/path")
	call(2, "guitar", "set", "レスポール", "--output", "low", "--output", "high")
	call(2, "guitar", "set", "レスポール", "--pickup", "invalid")
	call(1, "guitar", "use", "other")
	if s := call(0, "guitar", "list"); !strings.Contains(s, "* レスポール") || !strings.Contains(s, "high") || !strings.Contains(s, "neck") {
		t.Fatal(s)
	}
	call(0, "guitar", "use", "Fender Player Stratocaster")
	if s := call(0, "guitar", "list"); !strings.Contains(s, "* Fender Player Stratocaster") {
		t.Fatal(s)
	}
	call(0, "guitar", "off")
	call(2, "guitar", "remove", "レスポール")
	call(0, "guitar", "remove", "レスポール", "--yes")
	if s := call(0, "guitar", "list"); strings.Contains(s, "*") || strings.Contains(s, "レスポール") {
		t.Fatal(s)
	}
}
