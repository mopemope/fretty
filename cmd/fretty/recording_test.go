package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/mopemope/fretty.go/internal/recording"
)

func TestRecordingCLI(t *testing.T) {
	for _, args := range [][]string{{"recording", "play"}, {"recording", "play", "--file", "one", "two"}, {"recording", "play", "--config", "cfg", "--file", "one"}} {
		if run(args, io.Discard, io.Discard) != 2 {
			t.Fatal(args)
		}
	}
	if run([]string{"recording", "play", "--file", "one", "--config", "cfg"}, io.Discard, io.Discard) != 1 {
		t.Fatal("terminal/build guard")
	}
}

func TestRecordingList(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	var out bytes.Buffer
	args := []string{"recording", "list"}
	if run(args, &out, io.Discard) != 0 || out.String() != "No matching recordings.\n" {
		t.Fatal(out.String())
	}
	if _, err := os.Stat(filepath.Join(base, "fretty")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	for _, n := range []string{"0", "101", "bad", "-1"} {
		if run(append(args, "--limit", n), io.Discard, io.Discard) != 2 {
			t.Fatal(n)
		}
	}
	w, err := recording.New()
	if err != nil {
		t.Fatal(err)
	}
	if err = w.WriteBlock(make([]byte, 8*480)); err != nil {
		t.Fatal(err)
	}
	path, err := w.Finish(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if run(append(args, "--limit", "1"), &out, io.Discard) != 0 || out.String() != fmt.Sprintf("00:00.010  %q\n", path) {
		t.Fatal(out.String())
	}
	t.Setenv("XDG_DATA_HOME", "relative")
	if run(args, io.Discard, io.Discard) != 1 {
		t.Fatal("accepted invalid data directory")
	}
}
