//go:build cgo

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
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
		{"bad.nam", "NAM model"}, {"wrong-rate.nam", "48000 Hz"},
		{"missing.nam", "model_file:"}, {"~/amp model.nam", "model_file:"}, {"$MODELS/amp model.nam", "model_file:"},
		{".", "regular file"}, {"", "Set model_file"},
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

func TestStopSignals(t *testing.T) {
	if signal.Ignored(syscall.SIGHUP) {
		t.Skip("SIGHUP is ignored by the parent, as under nohup")
	}
	for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
		if !slices.Contains(stopSignals(), sig) {
			t.Errorf("%v does not stop playback cleanly", sig)
		}
	}
	signal.Ignore(syscall.SIGHUP)
	defer signal.Reset(syscall.SIGHUP)
	if slices.Contains(stopSignals(), os.Signal(syscall.SIGHUP)) {
		t.Error("an ignored SIGHUP would be handled again")
	}
}

func TestTUIRequiresTerminal(t *testing.T) {
	var out, stderr bytes.Buffer
	if code := run([]string{"tui", "--file", "../../examples/config.json"}, &out, &stderr); code != 1 || out.Len() != 0 || !strings.Contains(stderr.String(), "terminal") {
		t.Fatal(code, out.String(), stderr.String())
	}
}

func TestDiagnosticsCLI(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.json")
	var out, stderr bytes.Buffer
	check := func(code int, reason string, args ...string) {
		t.Helper()
		out.Reset()
		stderr.Reset()
		if got := run(args, &out, &stderr); got != code || out.Len() != 0 || !strings.Contains(stderr.String(), reason) {
			t.Fatalf("code=%d out=%q stderr=%q", got, out.String(), stderr.String())
		}
	}
	const example = "../../examples/config.json"
	check(2, "Usage", "nam", "--file", example, "--diagnostics")
	check(2, "Usage", "bypass", "--file", example, "--diagnostics", "")
	check(2, "Usage", "tui", "--file", example, "--other", path)
	check(1, "terminal", "tui", "--file", example, "--diagnostics", path)
	// Invalid placeholders fail before malgo initialization.
	check(1, "input_device", "bypass", "--file", example, "--diagnostics", path)
	info, err := os.Stat(path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	read := func() []byte {
		b, err := os.ReadFile(path)
		if err != nil || !json.Valid(b) || bytes.Contains(b, []byte("YOUR_")) || bytes.Contains(b, []byte(dir)) {
			t.Fatal(string(b), err)
		}
		return b
	}
	before := read()
	for _, key := range []string{`"version":5`, `"ui":"line"`, `"mode":"bypass"`, `"requested_frames":128`, `"input_period_frames":null`, `"output_period_frames":null`, `"kind":"open"`, `"callbacks":0`} {
		if !bytes.Contains(before, []byte(key)) {
			t.Fatal(key, string(before))
		}
	}
	check(1, "diagnostics:", "bypass", "--file", example, "--diagnostics", path)
	if !bytes.Equal(before, read()) {
		t.Fatal("overwritten")
	}
	cfg, err := os.ReadFile(example)
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "config.json")
	cfg = bytes.Replace(cfg, []byte(`""`), []byte(fmt.Sprintf("%q", filepath.Join(dir, "private.nam"))), 1)
	if err := os.WriteFile(file, cfg, 0600); err != nil {
		t.Fatal(err)
	}
	path = filepath.Join(dir, "nam.json")
	check(1, "model_file:", "nam", "--file", file, "--diagnostics", path)
	if b := read(); !bytes.Contains(b, []byte(`"kind":"model"`)) || !bytes.Contains(b, []byte(`"mode":"nam"`)) {
		t.Fatal(string(b))
	}
}
