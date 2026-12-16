package config

import (
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"strings"
)

const maxBytes = 64 << 10

type Config struct {
	Oversample    bool      // CLI-only request, subject to the playback budget.
	Compare       [2]string // CLI-only NAM files for playback-only riff comparison.
	LibraryDir    string    // CLI-only, never persisted.
	MIDIDevice    string    // CLI-only Linux raw MIDI input.
	Riff          bool      // CLI-only playback source, never set by a device file.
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
	ModelFile *string `json:"model_file"`
}

func readJSON(path string, dst any) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxBytes {
		return errors.New("設定ファイルが64 KiBを超えています")
	}
	if err := json.Unmarshal(data, dst, json.RejectUnknownMembers(true)); err != nil {
		return errors.New("設定のJSON、キー名または型が不正です")
	}
	return nil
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
	raw := fileConfig{ModelFile: new(string)}
	if err := readJSON(path, &raw); err != nil {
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
	if raw.ModelFile == nil {
		return Config{}, errors.New("model_file は文字列で指定してください")
	}
	return Config{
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
