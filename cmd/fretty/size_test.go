package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestModelCheckSize(t *testing.T) {
	for _, size := range []string{"Lite", "smallest", "full", "default"} {
		var stdout, stderr bytes.Buffer
		code := run([]string{"model", "check", "--file", "../../internal/nam/testdata/synthetic.nam", "--size", size}, &stdout, &stderr)
		if size == "Lite" || size == "smallest" {
			if code != 1 || !strings.Contains(stderr.String(), "Fixed-size") {
				t.Fatalf("%s: %d %s", size, code, stderr.String())
			}
		} else if code != 0 || !strings.Contains(stdout.String(), "size: "+size) {
			t.Fatalf("%s: %d %s", size, code, stderr.String())
		}
	}
}
