//go:build cgo

package main

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNAMCommand(t *testing.T) {
	model, err := os.ReadFile("../../internal/nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	abs := write("amp model.nam", model)
	write("bad.nam", []byte("invalid"))
	write("wrong-rate.nam", bytes.Replace(model, []byte("48000"), []byte("44100"), 1))
	t.Chdir(t.TempDir())
	t.Setenv("HOME", dir)
	t.Setenv("MODELS", dir)
	// YOUR_INPUT must fail pulseID before malgo can initialize a host backend.
	const body = `{"schema_version":1,"audio":{"input_device":"YOUR_INPUT","output_device":"YOUR_OUTPUT","input_channel":0,"sample_rate_hz":48000,"block_frames":256},"model_file":%q}`
	for _, tc := range []struct{ model, msg string }{
		{"amp model.nam", "input_device:"}, {abs, "input_device:"},
		{"bad.nam", "NAM モデル"}, {"wrong-rate.nam", "48000 Hz"},
		{"missing.nam", "model_file:"}, {"~/amp model.nam", "model_file:"}, {"$MODELS/amp model.nam", "model_file:"},
		{".", "通常ファイル"}, {"", "model_file が必要"},
	} {
		t.Run(tc.model, func(t *testing.T) {
			path := write("config.json", []byte(fmt.Sprintf(body, tc.model)))
			var out, errs bytes.Buffer
			code := run([]string{"nam", "--file", path}, &out, &errs)
			if code != 1 || out.Len() != 0 || !strings.Contains(errs.String(), tc.msg) {
				t.Fatalf("code=%d out=%q err=%q", code, out.String(), errs.String())
			}
		})
	}
}

func TestTUIRequiresTerminal(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := run([]string{"tui", "--file", "../../examples/config.json"}, &out, &stderr); code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "端末") {
		t.Fatal(code, out.String(), stderr.String())
	}
}
