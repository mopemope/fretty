package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

const clean = `{"schema_version":1,"name":"Clean","model_file":"amps/clean.nam","input_db":0,"output_db":-6}`

func TestLoadPreset(t *testing.T) {
	path := filepath.Join(t.TempDir(), "clean.json")
	t.Chdir(t.TempDir())
	t.Setenv("HOME", t.TempDir())
	t.Setenv("AMPS", t.TempDir())
	for _, model := range []string{"amps/clean.nam", "~/clean.nam", "$AMPS/clean.nam", "/opt/amps/../clean.nam"} {
		body := strings.Replace(clean, "amps/clean.nam", model, 1)
		body += strings.Repeat(" ", maxBytes-len(body))
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := LoadPreset(path)
		want := model
		if !filepath.IsAbs(model) {
			want = filepath.Join(filepath.Dir(path), model)
		}
		if err != nil || p != (Preset{Name: "Clean", ModelFile: want, OutputDB: -6}) {
			t.Fatalf("%+v, %v", p, err)
		}
	}
}

func TestPresetValidation(t *testing.T) {
	path := filepath.Join(t.TempDir(), "preset.json")
	check := func(body string, valid bool) {
		t.Helper()
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadPreset(path); (err == nil) != valid {
			t.Fatalf("unexpected result for %.120s: %v", body, err)
		}
	}
	for _, field := range []string{`"schema_version":1`, `"name":"Clean"`, `"model_file":"amps/clean.nam"`, `"input_db":0`, `"output_db":-6`} {
		key, _, _ := strings.Cut(field, ":")
		missing := strings.Replace(clean, field+",", "", 1)
		if missing == clean {
			missing = strings.Replace(clean, ","+field, "", 1)
		}
		check(missing, false)
		check(strings.Replace(clean, field, key+":null", 1), false)
		check(strings.Replace(clean, field, field+","+field, 1), false)
	}
	for _, extra := range []string{`"audio":{}`, `"input_device":"x"`, `"muted":false`, `"unknown":0`, `"na\u006de":"other"`} {
		check("{"+extra+","+clean[1:], false)
	}
	for _, change := range [][2]string{{":1,", ":2,"}, {"Clean", "　 "}, {"Clean", "\xff"}, {"amps/clean.nam", ` \t`}, {"name", "Name"}} {
		check(strings.Replace(clean, change[0], change[1], 1), false)
	}
	for _, field := range []string{`"input_db":0`, `"output_db":-6`} {
		key, _, _ := strings.Cut(field, ":")
		for _, value := range []string{"-60", "12", "-61", "13", "1.5", "1.0", `"0"`, "true"} {
			check(strings.Replace(clean, field, fmt.Sprintf("%s:%s", key, value), 1), value == "-60" || value == "12")
		}
	}
	check(clean+" {}", false)
	check(clean+strings.Repeat(" ", maxBytes+1-len(clean)), false)
}

func TestPresetRelativeModelPath(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "library", "set"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("library/set", filepath.Join(dir, "amps")); err != nil {
		t.Fatal(err)
	}
	// Lexically cleaning any of the three paths would select this other file.
	if err := os.WriteFile(filepath.Join(dir, "clean.nam"), []byte("other"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "library", "clean.nam"), []byte("expected"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "clean.json")
	for _, tc := range []struct {
		name, model string
		wantErr     error
	}{
		{"symlink parent", "amps/../clean.nam", nil},
		{"missing parent", "missing/../clean.nam", os.ErrNotExist},
		{"trailing slash", "clean.nam/", syscall.ENOTDIR},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(clean, "amps/clean.nam", tc.model, 1)
			if err := os.WriteFile(path, []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
			p, err := LoadPreset(path)
			if err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(p.ModelFile)
			if !errors.Is(err, tc.wantErr) || err == nil && string(data) != "expected" {
				t.Fatalf("read %q: got %q, %v; want error %v", p.ModelFile, data, err, tc.wantErr)
			}
		})
	}
}

func TestSplitConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "split.json")
	const shared = `{"id":"pre","kind":"nam","file":"pre.nam"}`
	const l = `{"id":"l","kind":"nam","role":"amp_cab","branch":"left","file":"l.nam"}`
	const r = `{"id":"r","kind":"nam","branch":"right","file":"r.nam"}`
	const cab = `{"id":"cab","kind":"ir","role":"cab","branch":"left","file":"cab.wav"}`
	load := func(blocks ...string) (Preset, error) {
		data := `{"schema_version":1,"name":"Split","input_db":0,"output_db":-12,"blocks":[` + strings.Join(blocks, ",") + `]}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return LoadRig(path)
	}
	for _, blocks := range [][]string{{l}, {r}, {l, shared, r}, {l, r, shared}, {strings.Replace(l, "left", "both", 1), r}, {strings.Replace(l, "left", "", 1), r, l}} {
		if _, err := load(blocks...); err == nil {
			t.Fatal(blocks)
		}
	}
	if p, err := load(shared, l, r, cab); err != nil || !p.DoubleCab() {
		t.Fatal("missing same-path warning", err)
	}
	if p, err := load(r, l, strings.Replace(cab, "left", "right", 1)); err != nil || p.DoubleCab() {
		t.Fatal("cross-path warning", err)
	}
}

func TestBlockSHA256(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hash.json")
	for _, tc := range []struct {
		hash  string
		valid bool
	}{
		{strings.Repeat("a", 64), true}, {strings.Repeat("A", 64), true},
		{strings.Repeat("g", 64), false}, {strings.Repeat("a", 63), false}, {"", false},
	} {
		data := `{"schema_version":1,"name":"Hash","input_db":0,"output_db":-12,"blocks":[{"id":"amp","kind":"nam","file":"amp.nam","sha256":"` + tc.hash + `"}]}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRig(path); (err == nil) != tc.valid {
			t.Fatal(tc.hash, err)
		}
	}
}

func TestMergeConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "merge.json")
	const left = `{"id":"l","kind":"nam","role":"amp_cab","branch":"left","file":"l.nam"}`
	const right = `{"id":"r","kind":"nam","branch":"right","file":"r.nam"}`
	const post = `{"id":"cab","kind":"ir","role":"cab","branch":"post","file":"cab.wav"}`
	const again = `{"id":"again","kind":"nam","branch":"left","file":"more.nam"}`
	for _, tc := range []struct {
		blocks []string
		valid  bool
	}{
		{[]string{post}, false}, {[]string{left, post, right}, false}, {[]string{left, right, post, again}, false},
		{[]string{left, right, post}, true},
	} {
		data := `{"schema_version":1,"name":"Merge","input_db":0,"output_db":-12,"blocks":[` + strings.Join(tc.blocks, ",") + `]}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := LoadRig(path)
		if (err == nil) != tc.valid || tc.valid && !p.DoubleCab() {
			t.Fatal(tc, err)
		}
	}
}

func TestDoubleCabPairs(t *testing.T) {
	amp := func(branch string) dsp.Block { return dsp.Block{Kind: "nam", Role: "amp_cab", Branch: branch} }
	cab := func(branch string) dsp.Block { return dsp.Block{Kind: "ir", Role: "cab", Branch: branch} }
	for _, tc := range []struct {
		blocks []dsp.Block
		want   []DoubleCabPair
	}{
		{[]dsp.Block{amp(""), cab("left"), cab("right")}, []DoubleCabPair{{1, 2, "left"}, {1, 3, "right"}}},
		{[]dsp.Block{amp(""), cab(""), amp("left"), amp("right"), cab("post"), amp("post"), cab("post")},
			[]DoubleCabPair{{1, 2, ""}, {3, 5, "left"}, {4, 5, "right"}, {6, 7, "post"}}},
		{[]dsp.Block{amp("left"), cab("right"), {Kind: "nam", Branch: "left"}, cab("left")}, nil},
	} {
		p := Preset{Rig: &dsp.Rig{Blocks: tc.blocks}}
		if got := p.DoubleCabPairs(); !slices.Equal(got, tc.want) {
			t.Fatalf("got %v, want %v", got, tc.want)
		}
	}
}
