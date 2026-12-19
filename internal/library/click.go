package library

import (
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// ClickSettings is shared by the UI across stream restarts. Playback always starts off.
type ClickSettings struct {
	BPM     int             `json:"bpm"`
	GainDB  int             `json:"gain_db"`
	Pattern dsp.DrumPattern `json:"pattern,omitzero"`
	CountIn bool            `json:"count_in,omitzero"`
}

func DefaultClick(outputDB int) ClickSettings {
	return ClickSettings{BPM: 120, GainDB: min(0, outputDB)}
}

func (c ClickSettings) valid() bool {
	return c.Pattern < dsp.PatternCount && c.BPM >= dsp.MinBPM && c.BPM <= dsp.MaxBPM &&
		c.GainDB >= dsp.MinGainDB && c.GainDB <= dsp.MaxGainDB
}

func LoadClick(outputDB int) (ClickSettings, error) {
	fallback := DefaultClick(outputDB)
	dir, err := stateDir()
	if err != nil {
		return fallback, err
	}
	path := filepath.Join(dir, "click.json")
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return fallback, nil
	}
	if err != nil {
		return fallback, err
	}
	const limit = 1024
	if !info.Mode().IsRegular() || info.Size() > limit {
		return fallback, errors.New("invalid click settings file")
	}
	f, err := os.Open(path)
	if err != nil {
		return fallback, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return fallback, err
	}
	var raw struct {
		BPM     int             `json:"bpm"`
		GainDB  *int            `json:"gain_db"`
		Pattern dsp.DrumPattern `json:"pattern"`
		CountIn bool            `json:"count_in"`
	}
	if len(data) <= limit && json.Unmarshal(data, &raw, json.RejectUnknownMembers(true)) == nil && raw.GainDB != nil {
		c := ClickSettings{BPM: raw.BPM, GainDB: *raw.GainDB, Pattern: raw.Pattern, CountIn: raw.CountIn}
		if c.valid() {
			return c, nil
		}
	}
	return fallback, errors.New("invalid click settings")
}

func (c ClickSettings) Save() error {
	if !c.valid() {
		return errors.New("invalid click settings")
	}
	dir, err := stateDir()
	if err != nil {
		return err
	}
	data, err := json.Marshal(c)
	if err != nil {
		return err
	}
	return writeState(filepath.Join(dir, "click.json"), data)
}
