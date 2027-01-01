package config

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const audio = `{"input_device":"in","output_device":"out","input_channel":0,"sample_rate_hz":48000,"block_frames":256}`
const valid = `{"schema_version":1,"audio":` + audio + `}`

func loadText(t *testing.T, body string) (Config, error) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	return Load(path)
}

func TestLoad(t *testing.T) {
	for _, frames := range []int{64, 128, 256, 512} {
		t.Run(fmt.Sprint(frames), func(t *testing.T) {
			got, err := loadText(t, strings.Replace(valid, "256", fmt.Sprint(frames), 1))
			want := Config{SchemaVersion: 1, Audio: Audio{InputDevice: "in", OutputDevice: "out", InputChannel: 0, SampleRateHz: 48000, BlockFrames: frames, RoomDecayMS: 600, MatchRigLevels: true}}
			if err != nil || got != want {
				t.Fatalf("got %+v, %v; want %+v", got, err, want)
			}
		})
	}
}

func TestModelPath(t *testing.T) {
	const path = "../models/missing.nam"
	got, err := loadText(t, strings.TrimSuffix(valid, "}")+`,"model_file":"`+path+`"}`)
	if err != nil || got.ModelFile != path {
		t.Fatalf("model_file=%q, err=%v", got.ModelFile, err)
	}
}

func TestRequired(t *testing.T) {
	for _, field := range []string{
		`"schema_version":1`,
		`"audio":` + audio,
		`"input_device":"in"`,
		`"output_device":"out"`,
		`"input_channel":0`,
		`"sample_rate_hz":48000`,
		`"block_frames":256`,
	} {
		key, _, _ := strings.Cut(field, ":")
		missing := strings.Replace(valid, field+",", "", 1)
		if missing == valid {
			missing = strings.Replace(valid, ","+field, "", 1)
		}
		for name, body := range map[string]string{"missing": missing, "null": strings.Replace(valid, field, key+":null", 1)} {
			t.Run(key+"/"+name, func(t *testing.T) {
				if _, err := loadText(t, body); err == nil {
					t.Fatal("accepted", body)
				}
			})
		}
	}
}

func TestInvalid(t *testing.T) {
	for _, tc := range []struct{ name, old, new string }{
		{"version", "1", "2"},
		{"negative", ":0", ":-1"},
		{"fraction", ":0", ":0.5"},
		{"string", ":0", `:"0"`},
		{"rate", "48000", "44100"},
		{"frames", "256", "32"},
		{"input", "in\"", "  \""},
		{"output", "out\"", "　\""},
		{"unknown", "{", `{"other":0,`},
		{"nested", "256", `256,"other":1`},
		{"duplicate", "256", `256,"block_frames":64`},
		{"case", "audio", "Audio"},
		{"utf8", "in\"", "\xff\""},
		{"second", "}}", "}} {}"},
		{"model null", "}}", `},"model_file":null}`},
		{"model number", "}}", `},"model_file":1}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := strings.Replace(valid, tc.old, tc.new, 1)
			if _, err := loadText(t, body); err == nil {
				t.Fatal("accepted", body)
			}
		})
	}
}

func TestSize(t *testing.T) {
	body := valid + strings.Repeat(" ", 65536-len(valid))
	if _, err := loadText(t, body); err != nil {
		t.Fatal(err)
	}
	if _, err := loadText(t, body+" "); err == nil {
		t.Fatal("accepted 64 KiB + 1")
	}
}

func TestExample(t *testing.T) {
	if _, err := Load("../../examples/config.json"); err != nil {
		t.Fatal(err)
	}
}

func TestGuitarDefaults(t *testing.T) {
	cfg, err := Load("../../examples/config.json")
	if err != nil {
		t.Fatal(err)
	}
	preset, err := LoadPreset("../../presets/demo.json")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Audio.BlockFrames != 128 || preset.InputDB != 0 || preset.OutputDB != 0 {
		t.Fatalf("frames=%d IN=%d OUT=%d", cfg.Audio.BlockFrames, preset.InputDB, preset.OutputDB)
	}
}

func TestRoomPercent(t *testing.T) {
	for _, v := range []string{`"room_percent":null`, `"room_percent":-1`, `"room_percent":101`, `"room_decay_ms":99`, `"room_decay_ms":4001`, `"room_decay_ms":null`, `"room_pre_delay_ms":-1`, `"room_pre_delay_ms":151`, `"room_pre_delay_ms":null`} {
		if _, err := loadText(t, strings.Replace(valid, `"block_frames"`, v+`,"block_frames"`, 1)); err == nil {
			t.Fatal(v)
		}
	}
	cfg, err := loadText(t, strings.Replace(valid, `"block_frames"`, `"room_percent":8,"block_frames"`, 1))
	if err != nil || cfg.Audio.RoomPercent != 8 || cfg.Audio.RoomDecayMS != 600 || cfg.Audio.RoomPreDelayMS != 0 {
		t.Fatal(cfg, err)
	}
}

func TestRoomPercentTOML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.toml")
	body := `schema_version = 1
[audio]
input_device = "in"
output_device = "out"
room_percent = 8
room_decay_ms = 2300
room_pre_delay_ms = 25
`
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Audio.RoomPercent != 8 || cfg.Audio.RoomDecayMS != 2300 || cfg.Audio.RoomPreDelayMS != 25 {
		t.Fatal(cfg, err)
	}
}
func TestMatchRigLevels(t *testing.T) {
	cfg, err := loadText(t, valid)
	if err != nil || !cfg.Audio.MatchRigLevels {
		t.Fatal("default", err)
	}
	for _, v := range []string{"false", "true", "null", "0"} {
		cfg, err := loadText(t, strings.Replace(valid, `"block_frames"`, `"match_rig_levels":`+v+`,"block_frames"`, 1))
		if v == "true" || v == "false" {
			if err != nil || cfg.Audio.MatchRigLevels != (v == "true") {
				t.Fatal(v, err)
			}
		} else if err == nil {
			t.Fatal("accepted", v)
		}
	}
}

func TestAutoNAMReference(t *testing.T) {
	for _, v := range []string{`"auto_nam_dbu":null`, `"auto_nam_dbu":41`, `"auto_nam_dbu":-41`} {
		if _, err := loadText(t, strings.Replace(valid, `"block_frames"`, v+`,"block_frames"`, 1)); err == nil {
			t.Fatal(v)
		}
	}
	cfg, err := loadText(t, strings.Replace(valid, `"block_frames"`, `"room_percent":8,"auto_nam_dbu":0,"block_frames"`, 1))
	if err != nil || cfg.Audio.RoomPercent != 8 || cfg.Audio.AutoNAMDBu == nil || *cfg.Audio.AutoNAMDBu != 0 {
		t.Fatal(cfg, err)
	}
}

func TestAutoNAMReferenceTOML(t *testing.T) {
	path := filepath.Join(t.TempDir(), "live.toml")
	body := `schema_version = 1
[audio]
input_device = "in"
output_device = "out"
room_percent = 8
auto_nam_dbu = 10.5
match_rig_levels = false
`
	if err := os.WriteFile(path, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Audio.RoomPercent != 8 || cfg.Audio.AutoNAMDBu == nil || *cfg.Audio.AutoNAMDBu != 10.5 || cfg.Audio.MatchRigLevels {
		t.Fatal(cfg, err)
	}
}

func TestRigLevelPaths(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.toml")
	if err := os.WriteFile(path, []byte(`schema_version=1
model_dir="models"
[audio]
input_device="in"
output_device="out"
rig_level_di="dry.wav"
rig_level_reference="clean.toml"
`), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadResolved(path)
	if err != nil || cfg.Audio.RigLevelDI != filepath.Join(dir, "dry.wav") || cfg.Audio.RigLevelReference != filepath.Join(dir, "clean.toml") || cfg.Audio.RigLevelDirs != cfg.AssetDirs {
		t.Fatal(cfg, err)
	}
	for _, v := range []string{"6.5", "-6.5", "0.1", "null", "0.5"} {
		f := filepath.Join(dir, "test.json")
		data := `{"schema_version":1,"name":"Rig","fine_trim_db":` + v + `,"input_db":0,"output_db":0,"blocks":[{"id":"a","kind":"nam","file":"amp.nam"}]}`
		if err := os.WriteFile(f, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadRig(f); (err == nil) != (v == "0.5") {
			t.Fatal(v, err)
		}
	}
}
