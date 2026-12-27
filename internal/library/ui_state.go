package library

import (
	"encoding/json/v2"
	"errors"
	"path/filepath"
)

// TunerPreferences excludes transient progress, input and output state.
type TunerPreferences struct {
	A4, Set, Target int
	Silent, Compact bool
}

// UIState restricts the local preference store to known files in the state directory.
type UIState uint8

const (
	ToneUsage UIState = iota
	DisplaySettings
	TunerSettings
	fxPresets
)

func (k UIState) path() (string, error) {
	dir, err := stateDir()
	if err != nil {
		return "", err
	}
	switch k {
	case ToneUsage:
		return filepath.Join(dir, "tone-usage.json"), nil
	case fxPresets:
		return filepath.Join(dir, "fx-presets.json"), nil
	case TunerSettings:
		return filepath.Join(dir, "tuner.json"), nil
	case DisplaySettings:
		return filepath.Join(dir, "display.json"), nil
	}
	return "", errors.New("unknown UI state")
}

const uiStateLimit = 2 << 20

func (k UIState) Load(dst any) error {
	path, err := k.path()
	if err != nil {
		return err
	}
	return loadUIState(path, dst)
}

func loadUIState(path string, dst any) error {
	data, err := readState(path, uiStateLimit)
	if err != nil || data == nil {
		return err
	}
	return json.Unmarshal(data, dst, json.RejectUnknownMembers(true))
}

// Update reads the latest file into a fresh dst, applies edit to it and
// publishes it under one lock. Discard dst if any step fails.
func (k UIState) Update(dst any, edit func() error) error {
	path, err := k.path()
	if err != nil {
		return err
	}
	return withStateLock(path, func() error {
		if err := loadUIState(path, dst); err != nil {
			return err
		}
		if err := edit(); err != nil {
			return err
		}
		return saveUIState(path, dst)
	})
}

func (k UIState) Save(src any) error {
	path, err := k.path()
	if err != nil {
		return err
	}
	return saveUIState(path, src)
}

func saveUIState(path string, src any) error {
	data, err := json.Marshal(src)
	if err != nil {
		return err
	}
	if len(data) >= uiStateLimit {
		return errors.New("oversized UI state")
	}
	return writeState(path, data)
}
