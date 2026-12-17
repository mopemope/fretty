package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestModelCheck(t *testing.T) {
	const fixture = "../../internal/nam/testdata/synthetic.nam"
	data, err := os.ReadFile(fixture)
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(p, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	named := write("test model.nam", strings.Replace(string(data), "{", `{"metadata":{"name":"Amp\u001b[2J\n\u009b\u202e"},`, 1))
	for _, tc := range []struct{ path, name string }{
		{fixture, "Unknown"}, {named, `"Amp\x1b[2J\n\u009b\u202e"`},
	} {
		var out, errs bytes.Buffer
		if code := run([]string{"model", "check", "--file", tc.path}, &out, &errs); code != 0 || errs.Len() != 0 {
			t.Fatal(code, errs.String())
		}
		for _, field := range []string{tc.name, "WaveNet", "0.5.4", "48000 Hz", "mono", "tested with finite output"} {
			if !strings.Contains(out.String(), field) {
				t.Fatalf("missing %q in %q", field, out.String())
			}
		}
	}
	for _, path := range []string{t.TempDir(), filepath.Join(t.TempDir(), "missing.nam"), write("bad.nam", "invalid"), write("rate.nam", strings.Replace(string(data), "48000", "44100", 1))} {
		var out, errs bytes.Buffer
		if code := run([]string{"model", "check", "--file", path}, &out, &errs); code != 1 || out.Len() != 0 || errs.Len() == 0 {
			t.Fatal(code, out.String(), errs.String())
		}
	}
}
