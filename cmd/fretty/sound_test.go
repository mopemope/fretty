package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestCompareFlags(t *testing.T) {
	cfg := "../../examples/config.json"
	for _, tc := range []struct {
		opts            string
		extended, match bool
		code            int
	}{
		{"", false, false, 0}, {"--extended", true, false, 0}, {"--match-rms", false, true, 0},
		{"--match-rms --extended", true, true, 0}, {"--extended --match-rms", true, true, 0},
		{"--extended --extended", false, false, 2}, {"--match-rms --bad", false, false, 2},
	} {
		args := append([]string{"tui", "--file", cfg, "--riff", "--compare", "a.nam", "b.nam"}, strings.Fields(tc.opts)...)
		called := false
		code := runCLI(args, io.Discard, io.Discard, func(c config.Config, _ io.Writer, _ bool, _ string, _ *dsp.Mono) error {
			called = true
			if c.ExtendedRiff != tc.extended || c.MatchRMS != tc.match || !c.Riff || c.Compare != [2]string{"a.nam", "b.nam"} {
				t.Fatal(tc)
			}
			return nil
		})
		if code != tc.code || called != (code == 0) {
			t.Fatal(tc, code)
		}
	}
}

func TestRigSound(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	t.Setenv("XDG_CONFIG_DIRS", dir)
	write := func(name string, b []byte) string {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, b, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	w := make([]byte, 44+2*25)
	copy(w, "RIFF")
	copy(w[8:], "WAVEfmt ")
	copy(w[36:], "data")
	for i, v := range map[int]int{4: len(w) - 8, 16: 16, 20: 1, 22: 1, 24: 48000, 32: 2, 34: 16, 40: 50} {
		binary.LittleEndian.PutUint16(w[i:], uint16(v))
	}
	binary.LittleEndian.PutUint32(w[28:], 96000)
	binary.LittleEndian.PutUint16(w[len(w)-2:], 32767)
	write("cab.wav", w)
	write("amp.nam", []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`))
	path := write("test.json", []byte(`{"schema_version":1,"name":"test","input_db":0,"output_db":0,"blocks":[{"kind":"nam","role":"amp_cab","id":"amp","file":"amp.nam","mix":1},{"kind":"ir","role":"cab","id":"cab","file":"cab.wav","mix":0.5}]}`))
	var out bytes.Buffer
	if code := run([]string{"rig", "check", "--file", path, "--sound"}, &out, &out); code != 0 {
		t.Fatal(code, out.String())
	}
	t.Log(out.String())
	for _, s := range []string{"No NAM ref", "Double Cab", "onset 24 samples", "Mix cancellation", "1000 Hz", "correlation +1.0000", "mono RMS", "Mono by band", "1200–3000 0.00", "chord", "Rest mean", "blocks OK"} {
		if !strings.Contains(out.String(), s) {
			t.Fatal(s)
		}
	}
}
