package main

import (
	"io"
	"testing"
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
