package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/mopemope/fretty/internal/config"
)

// Synthetic devices use the pactl 16/17 JSON field names and types.
// See https://github.com/pulseaudio/pulseaudio/blob/v17.0/src/utils/pactl.c
const setupSources = `[
  {"index":1,"name":"alsa_input.usb-one","description":"Audio Interface","sample_specification":"s32le 2ch 48000Hz","channel_map":"front-left,front-right","monitor_source":""},
  {"index":2,"name":"alsa_input.usb-two","description":"Audio Interface","sample_specification":"s32le 2ch 48000Hz","channel_map":"front-right,front-left","monitor_source":""},
  {"index":3,"name":"alsa_input.pci-mic","description":"Built-in \u001bMicrophone\n\u202e","sample_specification":"s16le 1ch 48000Hz","channel_map":"mono","monitor_source":""},
  {"index":4,"name":"custom_loop","description":"Monitor","sample_specification":"s16le 2ch 48000Hz","channel_map":"front-left,front-right","monitor_source":"alsa_output.pci-speakers"},
  {"index":5,"name":"unclassified","description":"Unknown","sample_specification":"s16le 1ch 48000Hz","channel_map":"mono"},
  {"index":6,"name":"bad_map","description":"Unknown channels","sample_specification":"s16le 2ch 48000Hz","channel_map":"n/a","monitor_source":""}
]`

const setupSinks = `[
  {"index":7,"name":"alsa_output.pci-speakers","description":"Built-in Audio","sample_specification":"s32le 2ch 48000Hz","channel_map":"front-left,front-right","monitor_source":"alsa_output.pci-speakers.monitor"},
  {"index":8,"name":"alsa_output.usb-mono","description":"USB Mono","sample_specification":"s16le 1ch 48000Hz","channel_map":"mono","monitor_source":"alsa_output.usb-mono.monitor"}
]`

func fakePactl(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("Linux pactl")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	if script != "" {
		if err := os.WriteFile(filepath.Join(dir, "pactl"), []byte("#!/bin/sh\n"+script), 0700); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPactlSetupCandidates(t *testing.T) {
	fakePactl(t, `test "$#" = 3 && test "$1" = --format=json && test "$2" = list || exit 2
case "$3" in
  sources) printf '%s' '`+setupSources+`' ;;
  sinks) printf '%s' '`+setupSinks+`' ;;
  *) exit 2 ;;
esac
`)
	inputs, err := setupDevices("sources")
	if err != nil || len(inputs) != 3 || inputs[2].Label != "Built-in Microphone" ||
		inputs[0].Channels != 2 || inputs[1].Channels != 2 || inputs[2].Channels != 1 {
		t.Fatal(inputs, err)
	}
	labels := deviceLabels(inputs)
	if !strings.Contains(labels[0], "Audio Interface (alsa_input.usb-one)") ||
		!strings.Contains(labels[1], "Audio Interface (alsa_input.usb-two)") {
		t.Fatal(labels)
	}
	outputs, err := setupDevices("sinks")
	if err != nil || len(outputs) != 1 || outputs[0].Name != "alsa_output.pci-speakers" {
		t.Fatal(outputs, err)
	}
}

func TestPactlSetupFailures(t *testing.T) {
	for _, tc := range []struct{ name, script, want string }{
		{"missing", "", "pactl was not found"},
		{"old", "echo 'unrecognized option --format=json' >&2; exit 1", "unrecognized option"},
		{"connection", "echo 'Connection failure: Connection refused' >&2; exit 1", "Connection refused"},
		{"non-JSON", "echo 'Source #1'", "invalid JSON"},
		{"empty", "echo '[]'", "No eligible audio inputs"},
		{"oversize", "exec /usr/bin/head -c 1048577 /dev/zero", "size limit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fakePactl(t, tc.script)
			if _, err := setupDevices("sources"); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("got %v, want %q", err, tc.want)
			}
		})
	}
}

func TestSetupWizard(t *testing.T) {
	inputs, err := parseSetupDevices([]byte(setupSources), "sources")
	if err != nil {
		t.Fatal(err)
	}
	outputs, err := parseSetupDevices([]byte(setupSinks), "sinks")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "fretty", "config.toml")
	for _, keys := range []string{"", "\x1b", "1\n\x03", "1\n1\n\x04", "1\n1\n1\n", "1\n1\n1\n\x1b", "2\r\n2\r\n1\r\n"} {
		var out bytes.Buffer
		if _, err := setupWizard(strings.NewReader(keys), &out, config.Setup{Path: path}, inputs, outputs); !errors.Is(err, errSetupCanceled) {
			t.Fatalf("keys %q: %v", keys, err)
		}
		if _, err := os.Lstat(filepath.Dir(path)); !os.IsNotExist(err) {
			t.Fatalf("setup left files after %q: %v", keys, err)
		}
	}
	var out bytes.Buffer
	// A single sink still needs a selection. Blank and out-of-range
	// channel values never advance the wizard, even for one-channel input.
	keys := "3\r\r2\r1\r\r2\r1\r\r"
	audio, err := setupWizard(strings.NewReader(keys), &out, config.Setup{Path: path}, inputs, outputs)
	if err != nil {
		t.Fatal(err)
	}
	if err := config.SaveSetup(path, audio); err != nil {
		t.Fatal(err)
	}
	output := out.String()
	if !strings.Contains(output, "Invalid selection. Choose 1–1.") {
		t.Fatal(output)
	}
	for _, message := range []string{"Audio input", "Input channel", "Channel 1", "Stereo output", "Review & save", path, "input_channel = 0"} {
		_, rest, ok := strings.Cut(output, message)
		if !ok {
			t.Fatalf("missing or out of sequence %q in %s", message, out.String())
		}
		output = rest
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.ModelFile != "" || cfg.Audio.InputDevice != inputs[2].Name ||
		cfg.Audio.OutputDevice != outputs[0].Name || cfg.Audio.InputChannel != 0 ||
		cfg.Audio.BlockFrames != 128 || cfg.Audio.SampleRateHz != 48000 {
		t.Fatal(cfg, err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out.Reset()
	audio, err = setupWizard(strings.NewReader("2\r\n2\r\n1\r\n\r\n"), &out, config.Setup{Path: path}, inputs, outputs)
	if err != nil || audio.InputChannel != 1 {
		t.Fatal(audio, err)
	}
	if menu := out.String(); !strings.Contains(menu, "2. Channel 2 (input_channel = 1)\n") || strings.Contains(menu, "front-right") || strings.Contains(menu, "front-left") {
		t.Fatal(menu)
	}
	if err := config.SaveSetup(path, audio); !errors.Is(err, os.ErrExist) {
		t.Fatalf("destination conflict: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("changed configuration", err)
	}
	files, err := os.ReadDir(filepath.Dir(path))
	if err != nil || len(files) != 1 {
		t.Fatal(files, err)
	}
}

func TestSetupExistingAndNonTTY(t *testing.T) {
	user, system := t.TempDir(), t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", user)
	t.Setenv("XDG_CONFIG_DIRS", system)
	path, err := config.UserPath()
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"config", "setup"}, &out, &stderr); code != 1 || !strings.Contains(stderr.String(), "fretty tui --demo") {
		t.Fatal(code, out.String(), stderr.String())
	}
	if _, err := os.Lstat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Fatal("non-interactive setup wrote to XDG", err)
	}
	if err := config.SaveSetup(filepath.Join(system, "fretty/config.toml"), config.Audio{InputDevice: "in", OutputDevice: "out"}); err != nil {
		t.Fatal(err)
	}
	if _, err := config.PrepareSetup(); err == nil || !strings.Contains(err.Error(), system) {
		t.Fatal("system configuration should remain read-only", err)
	}
	body := []byte("broken user config")
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, body, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := config.PrepareSetup(); err == nil || !strings.Contains(err.Error(), path) {
		t.Fatal(err)
	}
	if after, err := os.ReadFile(path); err != nil || !bytes.Equal(body, after) {
		t.Fatal("changed user config", err)
	}
}

func TestValidatePlaybackInputChannel(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	path := filepath.Join(t.TempDir(), "config.toml")
	const body = "schema_version=1\n[audio]\ninput_device='in'\noutput_device='out'\ninput_channel="
	for _, channel := range []string{"31", "32"} {
		if err := os.WriteFile(path, []byte(body+channel+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		var out, stderr bytes.Buffer
		if code := run([]string{"config", "validate", "--file", path}, io.Discard, &stderr); code != 0 {
			t.Fatal(channel, code, stderr.String())
		}
		stderr.Reset()
		code := run([]string{"config", "validate", "--playback", "--file", path}, io.Discard, &stderr)
		if channel == "31" {
			if code != 0 {
				t.Fatal(channel, code, stderr.String())
			}
			continue
		}
		if code != 1 || !strings.Contains(stderr.String(), "audio.input_channel") {
			t.Error(channel, code, stderr.String())
		}
		if code := doctor(path, &out); code != 1 || !strings.Contains(out.String(), "Device names · OK") ||
			!strings.Contains(out.String(), "Input channel · audio.input_channel") {
			t.Error(channel, code, out.String())
		}
	}
}

func TestValidatePlaybackAndOfflineTemplate(t *testing.T) {
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_CONFIG_DIRS", root)
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	var out, stderr bytes.Buffer
	if code := run([]string{"config", "validate"}, &out, &stderr); code != 0 {
		t.Fatal(code, stderr.String())
	}
	out.Reset()
	if code := run([]string{"config", "validate", "--playback", "--file", path}, &out, &stderr); code != 1 ||
		!strings.Contains(stderr.String(), "audio.input_device: replace the template placeholder") ||
		!strings.Contains(stderr.String(), "audio.output_device: replace the template placeholder") {
		t.Fatal(code, out.String(), stderr.String())
	}

	// Library and tone still work with the format-valid placeholders.
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	model, err := os.ReadFile("../../internal/nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	modelDir := filepath.Join(filepath.Dir(path), "models")
	if err := os.Mkdir(modelDir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(modelDir, "synthetic.nam"), model, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("model_dir = 'models'\n"), body...), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	stderr.Reset()
	if code := run([]string{"library", "list"}, &out, &stderr); code != 0 || !strings.Contains(out.String(), "synthetic.nam") {
		t.Fatal(code, out.String(), stderr.String())
	}
	if r := tone([]string{"search", "--json"}, strings.NewReader("{}")); r.Code != "ok" {
		t.Fatalf("tone search: %+v", r)
	}
}

// Generated by pactl 17.0-134-g77d25 with synthetic libpulse callbacks,
// including an ordinary source, a monitor called "loop" and its sink.
func TestPactlJSON(t *testing.T) {
	for kind, want := range map[string]string{"sources": "input", "sinks": "output"} {
		data, err := os.ReadFile("testdata/pactl-" + kind + ".json")
		if err != nil {
			t.Fatal(err)
		}
		devices, err := parseSetupDevices(data, kind)
		if err != nil || len(devices) != 1 || devices[0].Name != want {
			t.Fatal(kind, devices, err)
		}
		for _, bad := range []string{"s16le 2ch unknown", "s16le 2ch 0Hz", "s16le 1ch 48000Hz"} {
			malformed := bytes.ReplaceAll(data, []byte("s16le 2ch 48000Hz"), []byte(bad))
			if devices, err := parseSetupDevices(malformed, kind); err == nil {
				t.Fatal(kind, bad, devices)
			}
		}
		for _, field := range []string{"monitor_source", "sample_specification", "channel_map", "name"} {
			missing := bytes.ReplaceAll(data, []byte(`"`+field+`"`), []byte(`"missing"`))
			if devices, err := parseSetupDevices(missing, kind); err == nil {
				t.Fatal(kind, field, devices)
			}
		}
	}
}

func TestSetupArrows(t *testing.T) {
	devices := []setupDevice{{Name: "one", Channels: 2}, {Name: "two", Channels: 2}}
	setup := config.Setup{Current: &config.Config{Audio: config.Audio{InputDevice: "one", InputChannel: 1, OutputDevice: "two"}}}
	for _, tc := range []struct{ keys, input, output string }{
		{"\x1b[B\r\n\x1bOA\r\n\x1b[A\r\n\r\n", "two", "one"},
		{"\x1bOB1\n2\x1b[A\n\x1b[D\x1bOC\n\n", "one", "two"},
	} {
		var out bytes.Buffer
		in := iotest.OneByteReader(strings.NewReader(tc.keys))
		got, err := setupWizard(in, &out, setup, devices, devices)
		if err != nil || got.InputDevice != tc.input || got.InputChannel != 0 || got.OutputDevice != tc.output || !strings.Contains(out.String(), "↑↓") {
			t.Fatal(got, err, out.String())
		}
	}
	for _, tail := range []string{"\x1b", "\x1b[", "\x1bO", "\x1b[A", "\x1b[D\r\n", "\x1bOB\n", "\x1b[\x03\n", "\x04"} {
		in := iotest.OneByteReader(strings.NewReader("1\n1\n2\n" + tail))
		if _, err := setupWizard(in, io.Discard, setup, devices, devices); !errors.Is(err, errSetupCanceled) {
			t.Fatalf("unexpected save after %q: %v", tail, err)
		}
	}
}

func TestSetupReviewBack(t *testing.T) {
	inputs := []setupDevice{{Name: "stereo", Channels: 2}, {Name: "mono", Channels: 1}}
	outputs := []setupDevice{{Name: "first", Channels: 2}, {Name: "second", Channels: 2}}
	path := filepath.Join(t.TempDir(), "config.toml")
	const back = "1\r\n2\r\n1\r\nb\r\n"
	var out bytes.Buffer
	audio, err := setupWizard(strings.NewReader(back+"2\r\n2\r\n1\r\n2\r\n\r\n"), &out, config.Setup{Path: path}, inputs, outputs)
	if err != nil || audio.InputDevice != "mono" || audio.InputChannel != 0 || audio.OutputDevice != "second" || strings.Count(out.String(), "Review & save") != 2 || !strings.Contains(out.String(), "b + Enter") {
		t.Fatal(audio, err, out.String())
	}
	for _, keys := range []string{back, back + "\x1b", back + "2\n1\n2\n", back + back + "\x03", "1\n2\n1\nbad\n"} {
		if _, err := setupWizard(strings.NewReader(keys), io.Discard, config.Setup{Path: path}, inputs, outputs); !errors.Is(err, errSetupCanceled) {
			t.Fatal(keys, err)
		}
	}
}

func TestSetupWizardCurrentChoices(t *testing.T) {
	inputs := []setupDevice{{Name: "mono", Channels: 1}, {Name: "interface", Channels: 2}}
	outputs := []setupDevice{{Name: "first", Channels: 2}, {Name: "second", Channels: 2}}
	current := config.Config{Audio: config.Audio{
		InputDevice: "interface", InputChannel: 1, OutputDevice: "second",
		SampleRateHz: 48000, BlockFrames: 256,
	}}
	current.ModelFile = "saved.nam"
	setup := config.Setup{Path: "config.toml", Current: &current}
	var out bytes.Buffer
	// The current items are all second in their lists. Blank answers keep
	// those exact choices, even after going back from review.
	got, err := setupWizard(strings.NewReader("1\n1\n1\nb\n\n\n\n\n"), &out, setup, inputs, outputs)
	if err != nil || got.InputDevice != "interface" || got.InputChannel != 1 || got.OutputDevice != "second" {
		t.Fatal(got, err, out.String())
	}
	if text := out.String(); !strings.Contains(text, "256 frames") || strings.Contains(text, "BYPASS") ||
		!strings.Contains(text, "current") || !strings.Contains(text, "Enter to keep") {
		t.Fatal(text)
	}
	current.Audio.InputDevice = "offline\x1b[2J"
	current.Audio.OutputDevice = "unplugged"
	current.Audio.AutoNAMDBu = new(float64)
	out.Reset()
	// Missing devices and a channel outside the new source's range must
	// require a number. The final Enter is still a separate confirmation.
	got, err = setupWizard(strings.NewReader("\n1\n\n1\n\n2\n\n"), &out, setup, inputs, outputs)
	if err != nil || got.InputDevice != "mono" || got.InputChannel != 0 || got.OutputDevice != "second" ||
		strings.Count(out.String(), "Invalid selection") != 3 || strings.Contains(out.String(), "\x1b") {
		t.Fatal(got, err, out.String())
	}
	if text := out.String(); !strings.Contains(text, "unplugged") || !strings.Contains(text, "auto_nam_dbu") {
		t.Fatalf("missing unavailable output or retained input calibration warning: %s", text)
	}
}
