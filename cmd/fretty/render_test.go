package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

type renderHook func([]byte) (int, error)

func (f renderHook) Write(b []byte) (int, error) { return f(b) }

func TestRigRender(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CONFIG_DIRS", dir)
	dry, rig, asset, out := filepath.Join(dir, "dry.wav"), filepath.Join(dir, "amp.json"), filepath.Join(dir, "amp.nam"), filepath.Join(dir, "out.wav")
	wave := comparisonSine(1, 4800)
	binary.LittleEndian.PutUint16(wave[44:], 16384)
	binary.LittleEndian.PutUint16(wave[len(wave)-2:], 16384)
	files := map[string][]byte{
		dry:   wave,
		rig:   []byte(`{"schema_version":1,"name":"test","input_db":0,"output_db":0,"blocks":[{"kind":"nam","id":"amp","file":"amp.nam","mix":1,"bypass":true}]}`),
		asset: []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`),
	}
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	for path, data := range files {
		write(path, data)
	}
	checkRigReports(t, dry, rig)
	args := []string{"rig", "render", "--dry", dry, "--tail-ms", "500", "--bpm", "90"}
	var msg bytes.Buffer
	if code := run(append(slices.Clone(args), rig), &msg, &msg); code != 0 || !strings.Contains(msg.String(), "Preview only") || !strings.Contains(msg.String(), "Tail +500 ms") || !strings.Contains(msg.String(), "full -6.02 dBTP") || !strings.Contains(msg.String(), "90 BPM") {
		t.Fatal(code, msg.String())
	}
	// A 350 ms echo repeats beyond a quiet 2 s ending. Preview and
	// comparison must both describe the actual probe interval.
	delayed := bytes.Replace(files[rig], []byte(`"blocks"`), []byte(`"fx":{"delay":{"enabled":true,"time_ms":350,"feedback":0.95,"keep_dry":true,"mix":0.25}},"blocks"`), 1)
	write(rig, delayed)
	for _, sub := range []string{"render", "compare"} {
		msg.Reset()
		if code := run([]string{"rig", sub, "--dry", dry, "--tail-ms", "2000", rig}, &msg, &msg); code != 0 || !strings.Contains(msg.String(), "16800 frames") || !strings.Contains(msg.String(), "audio beyond render end") {
			t.Fatal(code, msg.String())
		}
	}
	write(rig, files[rig])
	assertMissing := func() {
		t.Helper()
		if _, err := os.Lstat(out); !os.IsNotExist(err) {
			t.Fatal("unexpected file", err)
		}
	}
	assertMissing()
	for _, bad := range [][]string{
		{"--out", out, rig},
		{"--dry", dry, "--out", out, "--oversample", "all", rig},
		{"--dry", dry, "--out", out, rig, rig},
		{"--dry", dry, "--out", out, "--tail-ms", "-1", rig},
		{"--dry", dry, "--out", out, "--tail-ms", "5001", rig},
		{"--dry", dry, "--out", out, "--tail-ms", "0", "--tail-ms", "1", rig},
		{"--dry", dry, "--out", out, "--out", out, rig},
	} {
		if run(append([]string{"rig", "render"}, bad...), io.Discard, io.Discard) == 0 {
			t.Error(bad)
		}
		assertMissing()
	}
	args = append(args, "--out", out, rig)
	for path, data := range files {
		hook := renderHook(func(b []byte) (int, error) {
			changed := slices.Clone(data)
			switch path {
			case dry:
				changed[44]++
			case rig:
				changed = bytes.Replace(changed, []byte("test"), []byte("other"), 1)
			case asset:
				changed = bytes.Replace(changed, []byte("[1]"), []byte("[2]"), 1)
			}
			write(path, changed)
			return len(b), nil
		})
		msg.Reset()
		if run(args, hook, &msg) == 0 || !strings.Contains(msg.String(), "changed during render") {
			t.Fatal(path, msg.String())
		}
		assertMissing()
		write(path, data)
	}
	if run(args, renderHook(func([]byte) (int, error) { return 0, io.ErrClosedPipe }), io.Discard) == 0 {
		t.Fatal("unreported render")
	}
	assertMissing()
	msg.Reset()
	if code := run(args, &msg, &msg); code != 0 || !strings.Contains(msg.String(), "Saved") {
		t.Fatal(code, msg.String())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	stereo, rate, err := dsp.DecodeBacking(data, 1)
	if err != nil || rate != 48000 || len(stereo) != 2 {
		t.Fatal(rate, err)
	}
	for _, ch := range stereo {
		if len(ch) != 28800 || ch[0] != .5 || ch[4799] != .5 || !slices.Equal(ch[4800:], make([]float32, 24000)) {
			t.Fatal(len(ch), ch[0], ch[4799])
		}
	}
	msg.Reset()
	if code := run([]string{"rig", "compare", "--dry", dry, "--tail-ms", "500", rig}, &msg, &msg); code != 0 || strings.Count(msg.String(), "Tail +500 ms") != 3 {
		t.Fatal(code, msg.String())
	}
}

func checkRigReports(t *testing.T, dry, rig string) {
	t.Helper()
	for _, sub := range []string{"render", "compare"} {
		for _, opts := range [][]string{
			{"--oversample=", "--oversample=1"},
			{"--oversample=2", "--oversample", "1"},
			{"--oversample", "invalid", "--oversample=1"},
			{"--full-scale-dbu", "0", "--full-scale-dbu=-3"},
		} {
			t.Run(sub+" "+strings.Join(opts, " "), func(t *testing.T) {
				out := filepath.Join(t.TempDir(), "out.wav")
				cmd := []string{"rig", sub, "--dry", dry}
				if sub == "render" {
					cmd = append(cmd, "--out", out)
				}
				cmd = append(cmd, opts...)
				var report bytes.Buffer
				if code := run(append(cmd, rig), &report, io.Discard); code != 2 || report.Len() != 0 {
					t.Errorf("exit %d, report %q", code, report.String())
				}
				if _, err := os.Lstat(out); !os.IsNotExist(err) {
					t.Fatal("unexpected file", err)
				}
			})
		}
	}
	for _, tc := range []struct{ sub, marker string }{
		{"compare", "trim suggestion"},
		{"render", "Preview only"},
		{"render", "Saved"},
	} {
		t.Run(tc.sub+" "+tc.marker, func(t *testing.T) {
			cmd := []string{"rig", tc.sub, "--dry", dry, "--oversample=1"}
			saved := filepath.Join(t.TempDir(), "published.wav")
			if tc.marker == "Saved" {
				cmd = append(cmd, "--out", saved)
			}
			hook := renderHook(func(b []byte) (int, error) {
				if bytes.Contains(b, []byte(tc.marker)) {
					return 0, io.ErrClosedPipe
				}
				return len(b), nil
			})
			var stderr bytes.Buffer
			if code := run(append(cmd, rig), hook, &stderr); code != 1 || !strings.Contains(stderr.String(), io.ErrClosedPipe.Error()) {
				t.Errorf("exit %d, stderr %q", code, stderr.String())
			}
			if tc.marker == "Saved" {
				data, err := os.ReadFile(saved)
				if err != nil {
					t.Fatal(err)
				}
				audio, rate, err := dsp.DecodeBacking(data, 1)
				if err != nil || rate != 48000 || len(audio) != 2 || len(audio[0]) != 4800 || !strings.Contains(stderr.String(), saved) {
					t.Errorf("invalid published WAV or missing path in error: %v, %q", err, stderr.String())
				}
			}
		})
	}
}
