package config

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/pelletier/go-toml/v2"
)

const maxBytes = 64 << 10

// AssetDirs holds independent bases for Rig references.
type AssetDirs struct {
	ModelDir string
	IRDir    string
}

type Config struct {
	Oversample        bool      // CLI-only request, subject to the playback budget.
	Compare           [2]string // CLI-only NAM files for playback-only riff comparison.
	ConfiguredLibrary bool      // --library without an explicit folder.
	LibraryDir        string    // CLI-only, never persisted.
	MIDIDevice        string    // CLI-only Linux raw MIDI input.
	Riff              bool      // CLI-only playback source, never set by a device file.
	AssetDirs
	PresetDir     string
	RigDir        string
	SchemaVersion int
	Audio         Audio
	Preset
}

type Audio struct {
	InputDevice  string
	OutputDevice string
	InputChannel int
	SampleRateHz int
	BlockFrames  int
}

// A nil pointer represents a missing or null required field.
type fileConfig struct {
	SchemaVersion *int `json:"schema_version"`
	Audio         *struct {
		InputDevice  *string `json:"input_device"`
		OutputDevice *string `json:"output_device"`
		InputChannel *int    `json:"input_channel"`
		SampleRateHz *int    `json:"sample_rate_hz"`
		BlockFrames  *int    `json:"block_frames"`
	} `json:"audio"`
	PresetDir *string `json:"preset_dir"`
	RigDir    *string `json:"rig_dir"`
	IRDir     *string `json:"ir_dir"`
	ModelDir  *string `json:"model_dir"`
	ModelFile *string `json:"model_file"`
}

// Preserve floating-point syntax even for 1.0 so integer fields stay strict.
// Reject dates and times before JSON encoding can turn them into strings.
func tomlValue(value any) (any, error) {
	switch v := value.(type) {
	case int64, string, bool:
	case float64:
		return jsontext.Value(strconv.AppendFloat(nil, v, 'e', -1, 64)), nil
	case map[string]any:
		for key, elem := range v {
			item, err := tomlValue(elem)
			if err != nil {
				return nil, err
			}
			v[key] = item
		}
	case []any:
		for i, elem := range v {
			item, err := tomlValue(elem)
			if err != nil {
				return nil, err
			}
			v[i] = item
		}
	default:
		return nil, errors.New("設定のTOMLの型が不正です")
	}
	return value, nil
}

// Return the original bytes for library change detection, including TOML comments.
func readFile(path string, dst any) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxBytes {
		return nil, errors.New("設定ファイルが64 KiBを超えています")
	}
	source := data
	if strings.EqualFold(filepath.Ext(path), ".toml") {
		var table map[string]any
		if toml.Unmarshal(data, &table) != nil {
			return nil, errors.New("設定のTOMLまたは型が不正です")
		}
		if _, err := tomlValue(table); err != nil {
			return nil, err
		}
		data, err = json.Marshal(table)
		if err != nil {
			return nil, errors.New("設定のTOMLの値が不正です")
		}
	}
	if err := json.Unmarshal(data, dst, json.RejectUnknownMembers(true)); err != nil {
		return nil, errors.New("設定の形式、キー名または型が不正です")
	}
	return source, nil
}

// ValidBlockFrames applies the same limits to device files and TUI overrides.
func ValidBlockFrames(n int) bool {
	switch n {
	case 64, 128, 256, 512:
		return true
	}
	return false
}

func Load(path string) (Config, error) {
	// Missing model_file means bypass. Explicit null clears the pointer.
	raw := fileConfig{
		ModelFile: new(string), ModelDir: new(string), IRDir: new(string),
		PresetDir: new(string), RigDir: new(string),
	}
	if _, err := readFile(path, &raw); err != nil {
		return Config{}, err
	}
	if raw.SchemaVersion == nil || *raw.SchemaVersion != 1 {
		return Config{}, errors.New("schema_version は 1 が必要です")
	}
	a := raw.Audio
	if a == nil {
		return Config{}, errors.New("audio が必要です")
	}
	if a.InputDevice == nil || strings.TrimSpace(*a.InputDevice) == "" {
		return Config{}, errors.New("audio.input_device が必要です")
	}
	if a.OutputDevice == nil || strings.TrimSpace(*a.OutputDevice) == "" {
		return Config{}, errors.New("audio.output_device が必要です")
	}
	if a.InputChannel == nil || *a.InputChannel < 0 {
		return Config{}, errors.New("audio.input_channel は0以上の整数が必要です")
	}
	if a.SampleRateHz == nil || *a.SampleRateHz != 48000 {
		return Config{}, errors.New("audio.sample_rate_hz は48000が必要です")
	}
	if a.BlockFrames == nil {
		return Config{}, errors.New("audio.block_frames が必要です")
	}
	if !ValidBlockFrames(*a.BlockFrames) {
		return Config{}, errors.New("audio.block_frames は64、128、256、512のいずれかを指定してください")
	}
	for _, field := range []struct {
		key string
		dir *string
	}{
		{"model_dir", raw.ModelDir}, {"ir_dir", raw.IRDir},
		{"preset_dir", raw.PresetDir}, {"rig_dir", raw.RigDir},
	} {
		if field.dir == nil || (*field.dir != "" && strings.TrimSpace(*field.dir) == "") {
			return Config{}, errors.New(field.key + " はフォルダーのパスを指定してください")
		}
	}
	if raw.ModelFile == nil {
		return Config{}, errors.New("model_file は文字列で指定してください")
	}
	return Config{
		PresetDir:     *raw.PresetDir,
		RigDir:        *raw.RigDir,
		AssetDirs:     AssetDirs{ModelDir: *raw.ModelDir, IRDir: *raw.IRDir},
		SchemaVersion: *raw.SchemaVersion,
		Audio: Audio{
			InputDevice:  *a.InputDevice,
			OutputDevice: *a.OutputDevice,
			InputChannel: *a.InputChannel,
			SampleRateHz: *a.SampleRateHz,
			BlockFrames:  *a.BlockFrames,
		},
		Preset: Preset{ModelFile: *raw.ModelFile},
	}, nil
}

// LoadResolved prepares device paths without opening the model or scanning its directory.
func LoadResolved(path string) (Config, error) {
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return Config{}, err
		}
	}
	cfg, err := Load(path)
	if err != nil {
		return Config{}, err
	}
	base := filepath.Dir(path)
	for _, dir := range []*string{&cfg.ModelDir, &cfg.IRDir, &cfg.PresetDir, &cfg.RigDir} {
		if *dir != "" && !filepath.IsAbs(*dir) {
			*dir = filepath.Join(base, *dir)
		}
	}
	if cfg.ModelDir != "" {
		base = cfg.ModelDir
	}
	if strings.TrimSpace(cfg.ModelFile) != "" && !filepath.IsAbs(cfg.ModelFile) {
		cfg.ModelFile = filepath.Join(base, cfg.ModelFile)
	}
	return cfg, nil
}

// LoadPreset and LoadRig resolve command-line paths before resolving the
// references inside the selected file. Library entries already have full paths.
func (cfg Config) LoadPreset(file string) (Preset, error) {
	return LoadPresetWithModelDir(resolveAsset("", cfg.PresetDir, file), cfg.ModelDir)
}

func (cfg Config) LoadRig(file string) (Preset, error) {
	return LoadRigWithDirs(resolveAsset("", cfg.RigDir, file), cfg.AssetDirs)
}

// Explicit local paths are relative to the referring file, or the working
// directory when the reference came from the command line.
// Let the OS resolve symlinks, embedded .. and trailing separators.
func resolveAsset(path, base, file string) string {
	if filepath.IsAbs(file) {
		return file
	}
	if base != "" && !strings.HasPrefix(file, "./") && !strings.HasPrefix(file, "../") {
		return strings.TrimSuffix(base, "/") + "/" + file
	}
	if path == "" {
		return file
	}
	dir, _ := filepath.Split(path)
	if strings.HasPrefix(file, "./") && !strings.HasPrefix(file, ".//") {
		file = file[2:]
	}
	return dir + file
}
