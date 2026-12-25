package library

import (
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
)

// UIState restricts the local preference store to known files in the state directory.
type UIState uint8

const (
	ToneUsage UIState = iota
	DisplaySettings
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
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Size() > uiStateLimit {
		return errors.New("invalid UI state file")
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, uiStateLimit+1))
	if err != nil {
		return err
	}
	if len(data) > uiStateLimit {
		return errors.New("oversized UI state")
	}
	return json.Unmarshal(data, dst, json.RejectUnknownMembers(true))
}
func (k UIState) Save(src any) error {
	path, err := k.path()
	if err != nil {
		return err
	}
	data, err := json.Marshal(src)
	if err != nil {
		return err
	}
	if len(data) >= uiStateLimit {
		return errors.New("oversized UI state")
	}
	return writeState(path, data)
}
