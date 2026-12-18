package dsp

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCheckNAM(t *testing.T) {
	const path = "../nam/testdata/synthetic.nam"
	info, err := CheckNAM(path)
	if err != nil || info.Backend != "Go" || info.Architecture != "WaveNet" || info.Version != "0.5.4" || info.SampleRate != 48000 || info.Size != "default" || len(info.Sizes) != 0 || info.Loudness != nil {
		t.Fatalf("info=%+v err=%v", info, err)
	}
	m, err := LoadNAM(path)
	if err != nil {
		t.Fatal(err)
	}
	samples := []float32{1, 1, 1}
	if !m.Process(samples, samples) || samples[0] != 0 || samples[1] != 0 || samples[2] != 0 {
		t.Fatalf("playback not muted: %v", samples)
	}
}

func TestLoadNAMRejectsInvalid(t *testing.T) {
	const linear = `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`
	path := filepath.Join(t.TempDir(), "bad.nam")
	for name, body := range map[string]string{
		"empty":              "",
		"malformed":          "{",
		"missing rate":       strings.Replace(linear, `"sample_rate":48000,`, "", 1),
		"wrong rate":         strings.Replace(linear, "48000", "44100", 1),
		"effective rate":     strings.Replace(linear, `"sample_rate":48000`, `"sample_rate":48000,"SAMPLE_RATE":44100`, 1),
		"stereo":             strings.Replace(linear, `"bias":false`, `"bias":false,"in_channels":2,"out_channels":2`, 1),
		"wrong architecture": strings.Replace(linear, "Linear", "Unknown", 1),
	} {
		t.Run(name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			if m, err := LoadNAM(path); err == nil || m != nil {
				t.Fatalf("model=%v err=%v", m, err)
			}
		})
	}
}

func TestNAMFileLimit(t *testing.T) {
	const limit = 16 << 20
	model, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	// Put the closing brace at the last allowed byte so a short read
	// invalidates the JSON. The extra byte is legal trailing whitespace.
	model = bytes.TrimSpace(model)
	data := bytes.Repeat([]byte(" "), limit+1)
	copy(data[limit-len(model):limit], model)
	path := filepath.Join(t.TempDir(), "large.nam")
	if err := os.WriteFile(path, data[:limit], 0600); err != nil {
		t.Fatal(err)
	}
	if info, err := CheckNAM(path); err != nil || info.Architecture != "WaveNet" {
		t.Fatalf("16 MiB model: %+v, %v", info, err)
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if m, err := LoadNAM(path); m != nil || !errors.Is(err, errNAMSize) {
		t.Fatal(m, err)
	}
}

func TestCheckNAMNonFiniteTail(t *testing.T) {
	// A 512-sample delay keeps the first two blocks finite. A positive
	// input then overflows when added to the large but finite bias.
	model := `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":513,"bias":true},"weights":[` + strings.Repeat("0,", 512) + `3e38,3.4e38]}`
	path := filepath.Join(t.TempDir(), "tail.nam")
	if err := os.WriteFile(path, []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := CheckNAM(path); err == nil || !strings.Contains(err.Error(), "Non-finite") {
		t.Fatalf("tail fault: %v", err)
	}
}

func TestReadNAMInto(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "model.nam")
	if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	scratch := make([]byte, 8)
	data, err := ReadNAMInto(path, 2, scratch)
	if err != nil || string(data) != "{}" || &data[0] != &scratch[0] {
		t.Fatal(data, err)
	}
	for _, size := range []int64{1, 3, maxNAMBytes + 1} {
		if _, err := ReadNAMInto(path, size, scratch); err == nil {
			t.Fatal("accepted wrong size", size)
		}
	}
	if _, err := ReadNAMInto(dir, 2, scratch); err == nil {
		t.Fatal("accepted directory")
	}
	if err := os.Truncate(path, maxNAMBytes+1); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadNAMInto(path, 2, scratch); !errors.Is(err, errNAMSize) {
		t.Fatal(err)
	}
}
