//go:build linux && cgo

package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestSetupEscapeTimeout(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	// A lone Escape cancels while the other end is still connected.
	if _, err := w.WriteString("\x1b"); err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(3*time.Second, func() { r.Close() })
	defer timer.Stop()
	devices := []setupDevice{{Name: "one", Channels: 2}}
	if _, err := setupWizard(r, io.Discard, config.Setup{}, devices, devices); !errors.Is(err, errSetupCanceled) {
		t.Fatal(err)
	}
}

func TestSetupTerminalWithoutPlayback(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_DIRS", t.TempDir())
	master, err := os.OpenFile("/dev/ptmx", os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	fd := int(master.Fd())
	if err := unix.IoctlSetPointerInt(fd, unix.TIOCSPTLCK, 0); err != nil {
		t.Fatal(err)
	}
	n, err := unix.IoctlGetUint32(fd, unix.TIOCGPTN)
	if err != nil {
		t.Fatal(err)
	}
	tty, err := os.OpenFile(fmt.Sprintf("/dev/pts/%d", n), os.O_RDWR|unix.O_NOCTTY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer tty.Close()
	old := os.Stdin
	os.Stdin = tty
	defer func() { os.Stdin = old }()
	timer := time.AfterFunc(10*time.Second, func() { master.Close() })
	defer timer.Stop()

	opens := 0
	play := func(config.Config, io.Writer, bool, string, *dsp.Mono) error {
		opens++
		return errors.New("unexpected playback")
	}
	path, err := config.UserPath()
	if err != nil {
		t.Fatal(err)
	}
	fakePactl(t, "exec /usr/bin/sleep 15")
	var failure bytes.Buffer
	if code := runCLI([]string{"config", "setup"}, tty, &failure, play); code != 1 || !strings.Contains(failure.String(), "Timed out") || opens != 0 {
		t.Fatal(code, opens, failure.String())
	}
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Fatal("timeout published config", err)
	}

	fakePactl(t, `case "$*" in
	"--format=json list sources") exec /usr/bin/cat testdata/pactl-sources.json ;;
	"--format=json list sinks") exec /usr/bin/cat testdata/pactl-sinks.json ;;
	*) exit 2 ;;
esac`)
	// Blank input cannot select the sole source or sink. Channel 3 is invalid.
	for i, keys := range []string{"\n1\n3\n2\n\n1\n\x1b\n", "1\n1\n1\nb\n\x1b[B\n\x1bOA\n1\n\n"} {
		if _, err := master.WriteString(keys); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		if code := runCLI([]string{"config", "setup"}, tty, &stderr, play); code != 0 || opens != 0 {
			t.Fatal(code, opens, stderr.String())
		}
		if i == 0 {
			if _, err := os.Lstat(path); !os.IsNotExist(err) {
				t.Fatal("canceled setup published config", err)
			}
		}
	}
	cfg, err := config.Load(path)
	if err != nil || cfg.Audio.InputDevice != "input" || cfg.Audio.OutputDevice != "output" || cfg.Audio.InputChannel != 1 || cfg.ModelFile != "" {
		t.Fatal(cfg, err)
	}

	// Re-run with a disconnected output. Enter keeps the available input and
	// its second channel. Neither a canceled review nor a no-op should write.
	const original = `schema_version = 1
model_dir = "../models"
model_file = "clean.nam"
[audio]
input_device = 'input' # interface
input_channel = 1
output_device = "disconnected" # speakers
block_frames = 256
room_percent = 13
auto_nam_dbu = 0.0
`
	if err := os.WriteFile(path, []byte(original), 0600); err != nil {
		t.Fatal(err)
	}
	for i, keys := range []string{"\n\n1\n\x1b\n", "\n\n1\n\n", "\n\n\n\n"} {
		before, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := master.WriteString(keys); err != nil {
			t.Fatal(err)
		}
		var stderr bytes.Buffer
		if code := runCLI([]string{"config", "setup"}, tty, &stderr, play); code != 0 || opens != 0 {
			t.Fatal(code, opens, stderr.String())
		}
		after, err := os.Stat(path)
		if err != nil || os.SameFile(before, after) != (i != 1) {
			t.Fatalf("step %d: unexpected file replacement or missing update: %v", i, err)
		}
		want := original
		if i != 0 {
			want = strings.Replace(original, "disconnected", "output", 1)
		}
		if got, err := os.ReadFile(path); err != nil || string(got) != want {
			t.Fatalf("step %d: %s, %v", i, got, err)
		}
	}
}
