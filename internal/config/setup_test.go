package config

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setupFile(t *testing.T, body string) string {
	t.Helper()
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())
	path, err := Init()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestSetupEditsOnlyDeviceFields(t *testing.T) {
	const header = "schema_version = 1\nmodel_dir = '../amps'\nir_dir = 'irs'\npreset_dir = 'tones'\nrig_dir = 'rigs'\nmodel_file = 'input_device.nam'\n"
	for _, body := range []string{
		"[audio]\n'input_device' = 'before' # source\noutput_device = \"\"\"old\"\"\"\ninput_channel = 0x0\nblock_frames = 512\nauto_nam_dbu = -2.50\nroom_percent = 24",
		"[\"audio\"]\ninput_device = 'before'\noutput_device = 'old'\n# input_channel = 0",
		"audio.input_device = 'before'\naudio . 'output_device' = 'old'\n",
		"audio = { input_device = 'before', output_device = 'old', room_percent = 8 }",
	} {
		path := setupFile(t, strings.ReplaceAll(header+body, "\n", "\r\n"))
		setup, err := PrepareSetup()
		if err != nil || setup.Current == nil {
			t.Fatal(setup, err)
		}
		devices := Audio{InputDevice: `in'"\port`, InputChannel: 1, OutputDevice: "speakers"}
		changed, err := setup.Save(t.Context(), devices)
		if err != nil || !changed {
			t.Fatal(body, changed, err)
		}
		got, err := Load(path)
		if err != nil || got.Audio.InputDevice != devices.InputDevice || got.Audio.InputChannel != 1 || got.Audio.OutputDevice != devices.OutputDevice {
			t.Fatal(body, got, err)
		}
		data, err := os.ReadFile(path)
		if err != nil || !bytes.HasPrefix(data, []byte(strings.ReplaceAll(header, "\n", "\r\n"))) ||
			bytes.Contains(bytes.ReplaceAll(data, []byte("\r\n"), nil), []byte("\n")) {
			t.Fatal(string(data), err)
		}
		for _, text := range []string{"# source", "# input_channel = 0", "auto_nam_dbu = -2.50", "block_frames = 512", "room_percent = 24", "room_percent = 8"} {
			if strings.Contains(body, text) && !bytes.Contains(data, []byte(text)) {
				t.Fatalf("lost %q in %s", text, data)
			}
		}
	}
}

func TestSetupRejectsChangedOrUnsafeFiles(t *testing.T) {
	for _, mode := range []string{"canceled", "concurrent edit", "symlink", "invalid device", "oversize"} {
		t.Run(mode, func(t *testing.T) {
			body := string(example)
			if mode == "oversize" {
				body += "#" + strings.Repeat("x", maxBytes-len(body)-1)
			}
			path := setupFile(t, body)
			setup, err := PrepareSetup()
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			audio := Audio{InputDevice: "new.interface", OutputDevice: "new.speakers"}
			switch mode {
			case "canceled":
				cancel()
			case "concurrent edit":
				body += "\n# user edit\n"
				if err := os.WriteFile(path, []byte(body), 0600); err != nil {
					t.Fatal(err)
				}
			case "symlink":
				other := filepath.Join(t.TempDir(), "elsewhere")
				if err := os.Rename(path, other); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(other, path); err != nil {
					t.Fatal(err)
				}
				if _, err := PrepareSetup(); err == nil {
					t.Fatal("accepted symlink")
				}
			case "invalid device":
				audio.OutputDevice = "default"
			}
			if changed, err := setup.Save(ctx, audio); changed || err == nil || mode == "canceled" && !errors.Is(err, context.Canceled) {
				t.Fatal(changed, err)
			}
			if got, err := os.ReadFile(path); err != nil || string(got) != body {
				t.Fatal("file changed", err)
			}
			if files, err := os.ReadDir(filepath.Dir(path)); err != nil || len(files) != 1 {
				t.Fatal(files, err)
			}
		})
	}
}

func TestSetupConcurrentUpdate(t *testing.T) {
	path := setupFile(t, string(example))
	setup, err := PrepareSetup()
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	for _, input := range []string{"first", "second"} {
		go func() {
			_, err := setup.Save(t.Context(), Audio{InputDevice: input, OutputDevice: "speakers"})
			results <- err
		}()
	}
	if a, b := <-results, <-results; (a == nil) == (b == nil) {
		t.Fatal(a, b)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Contains(after, []byte("# room_percent = 8")) || bytes.Contains(after, []byte("YOUR_")) {
		t.Fatal(string(after), err)
	}
}
