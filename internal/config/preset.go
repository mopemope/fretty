package config

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// Preset holds the model and initial gains. Legacy configurations start unnamed at 0 dB.
type Preset struct {
	RigPath           string `json:"-"` // Absolute source path for catalog navigation only.
	RigHash           string // Digest of the source library file, never serialized.
	Rig               *dsp.Rig
	Name              string
	ModelFile         string
	InputDB, OutputDB int
	GainMemory        GainMemory
}

func LoadPreset(path string) (Preset, error) {
	return LoadPresetWithModelDir(path, "")
}

func LoadPresetWithModelDir(path, modelDir string) (Preset, error) {
	var value jsontext.Value
	if _, err := readFile(path, &value); err != nil {
		return Preset{}, err
	}
	return decodePreset(path, modelDir, value)
}

func decodePreset(path, modelDir string, value jsontext.Value) (Preset, error) {
	var raw struct {
		SchemaVersion *int    `json:"schema_version"`
		Name          *string `json:"name"`
		ModelFile     *string `json:"model_file"`
		InputDB       *int    `json:"input_db"`
		OutputDB      *int    `json:"output_db"`
	}
	if err := json.Unmarshal(value, &raw, json.RejectUnknownMembers(true)); err != nil {
		return Preset{}, fieldError(err)
	}
	if raw.SchemaVersion == nil || *raw.SchemaVersion != 1 {
		return Preset{}, errors.New("Set schema_version to 1")
	}
	if raw.Name == nil || strings.TrimSpace(*raw.Name) == "" {
		return Preset{}, errors.New("Missing name")
	}
	if raw.ModelFile == nil || !validNonemptyString(*raw.ModelFile) {
		return Preset{}, errors.New("Missing model_file")
	}
	valid := func(db *int) bool { return db != nil && *db >= dsp.MinGainDB && *db <= dsp.MaxGainDB }
	if !valid(raw.InputDB) || !valid(raw.OutputDB) {
		return Preset{}, errors.New("Set input_db and output_db to integers from -60 to 12")
	}
	model := resolveAsset(path, modelDir, *raw.ModelFile)
	return Preset{Name: *raw.Name, ModelFile: model, InputDB: *raw.InputDB, OutputDB: *raw.OutputDB}, nil
}
