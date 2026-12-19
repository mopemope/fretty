package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestTOMLExamples(t *testing.T) {
	for _, tc := range []struct {
		base string
		load func(string) (Preset, error)
	}{
		{"../../presets/demo", LoadPreset},
		{"../../examples/rig", LoadRig},
	} {
		want, err := tc.load(tc.base + ".json")
		if err != nil {
			t.Fatal(err)
		}
		got, err := tc.load(tc.base + ".toml")
		if err != nil {
			t.Fatal(err)
		}
		got.RigPath, got.RigHash = want.RigPath, want.RigHash
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: TOML and JSON differ", tc.base)
		}
	}
}

func TestTOMLValidation(t *testing.T) {
	const header = "schema_version = 1\nname = 'Test'\ninput_db = 0\noutput_db = -3\n"
	const preset = header + "model_file = 'test.nam'\n"
	const rig = header + `[[blocks]]
id = 'amp'
kind = 'nam'
file = 'test.nam'
mix = 0.75
`
	path := filepath.Join(t.TempDir(), "test.toml")
	for _, tc := range []struct {
		load func(string) (Preset, error)
		body string
	}{
		{LoadPreset, strings.Replace(preset, "-3", "-3.0", 1)},
		{LoadPreset, strings.Replace(preset, "-3", "-61", 1)},
		{LoadPreset, preset + "muted = true"},
		{LoadPreset, preset + "name = 'duplicate'"},
		{LoadRig, rig + "[gain_memory]\nactive='C'\nother_input_db=0\nother_output_db=0"},
		{LoadRig, rig + "[gain_memory]\nactive='A'\nother_input_db=0"},
		{LoadRig, rig + "[gain_memory]\nactive='B'\nother_input_db=-61\nother_output_db=0"},
		{LoadRig, rig + "[gain_memory]\nactive='B'\nother_input_db=0\nother_output_db=13"},
		{LoadRig, rig + "[blocks.eq]\nunknown = true"},
		{LoadRig, rig + "tags = [2026-01-01]"},
		{LoadRig, rig + "in_db = 1.0"},
		{LoadRig, strings.Replace(rig, "0.75", "nan", 1)},
		{LoadRig, strings.Replace(rig, "[[blocks]]", "[blocks]", 1)},
		{LoadRig, rig + strings.Repeat(" ", maxBytes)},
	} {
		if err := os.WriteFile(path, []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := tc.load(path); err == nil {
			t.Errorf("accepted %.180s", tc.body)
		}
	}
}

func TestModelDirReferences(t *testing.T) {
	dir := t.TempDir()
	models := filepath.Join(dir, "my models")
	path := filepath.Join(dir, "settings.toml")
	header := "schema_version = 1\nname = 'Test'\ninput_db = 0\noutput_db = -3\n"
	for _, tc := range []struct{ base, file, want string }{
		{models, "amp.nam", models + "/amp.nam"},
		{models, "set/amp.nam", models + "/set/amp.nam"},
		{models, "set/../amp.nam", models + "/set/../amp.nam"},
		{models, "/other/amp.nam", "/other/amp.nam"},
		{models, "./amp.nam", dir + "/amp.nam"},
		{models, "../amp.nam", dir + "/../amp.nam"},
		{"", "set/amp.nam", dir + "/set/amp.nam"},
	} {
		if err := os.WriteFile(path, []byte(header+"model_file = '"+tc.file+"'"), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := LoadPresetWithModelDir(path, tc.base)
		if err != nil || p.ModelFile != tc.want {
			t.Fatalf("preset %+v: %q, %v", tc, p.ModelFile, err)
		}
		body := header + `[[blocks]]
id = "amp"
kind = "nam"
file = "` + tc.file + `"
[[blocks]]
id = "cab"
kind = "ir"
file = "ir/cab.wav"
`
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		p, err = LoadRigWithDirs(path, AssetDirs{ModelDir: tc.base})
		if err != nil {
			t.Fatal(err)
		}
		if p.Rig.Blocks[0].File != tc.want || p.Rig.Blocks[1].File != dir+"/ir/cab.wav" {
			t.Fatalf("rig %+v: %+v", tc, p.Rig.Blocks)
		}
	}
}

func TestRigIRDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "room.toml")
	irs := filepath.Join(dir, "other IRs")
	for _, tc := range []struct{ base, file, want string }{
		{irs, "cab.wav", irs + "/cab.wav"},
		{irs, "rooms/hall.wav", irs + "/rooms/hall.wav"},
		{irs, "./local.wav", dir + "/local.wav"},
		{irs, "../hall.wav", dir + "/../hall.wav"},
		{irs, "/shared/cab.wav", "/shared/cab.wav"},
		{"", "cab.wav", dir + "/cab.wav"},
	} {
		body := `schema_version = 1
name = "Room"
input_db = 0
output_db = 0
[[blocks]]
id = "room"
kind = "ir"
role = "room"
file = "` + tc.file + `"
`
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		p, err := LoadRigWithDirs(path, AssetDirs{ModelDir: "/models", IRDir: tc.base})
		if err != nil || p.Rig.Blocks[0].File != tc.want {
			t.Fatalf("case %+v: %+v, %v", tc, p.Rig, err)
		}
	}
}
