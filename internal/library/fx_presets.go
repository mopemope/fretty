package library

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"syscall"

	"github.com/mopemope/fretty/internal/dsp"
)

// Each slot has three independent groups. The zero group is an empty preset.
type FXBank [6]dsp.FX

type fxFile struct {
	Version int     `json:"version"`
	Slots   *FXBank `json:"slots"`
}

func (b FXBank) validate() error {
	for _, slot := range b {
		if err := slot.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func LoadFXPresets() (FXBank, error) {
	// A missing file starts an empty bank. Reject explicit null and partial files.
	var raw jsontext.Value
	if err := fxPresets.Load(&raw); err != nil || len(raw) == 0 {
		return FXBank{}, err
	}
	var file fxFile
	if err := json.Unmarshal(raw, &file, json.RejectUnknownMembers(true)); err != nil {
		return FXBank{}, err
	}
	if file.Version != 1 || file.Slots == nil {
		return FXBank{}, errors.New("invalid FX preset file")
	}
	if err := file.Slots.validate(); err != nil {
		return FXBank{}, err
	}
	return *file.Slots, nil
}

var ErrFXChanged = errors.New("FX presets changed or unreadable")

// Serialize the version check and atomic replacement across local sessions.
func SaveFXPresets(previous, next FXBank) error {
	if err := next.validate(); err != nil {
		return err
	}
	dir, err := stateDir()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	if err := directDirectory(dir); err != nil {
		return err
	}
	folder, err := openScanDir(dir)
	if err != nil {
		return err
	}
	defer folder.Close()
	if err := syscall.Flock(int(folder.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return err
	}
	if current, err := LoadFXPresets(); err != nil || current != previous {
		return ErrFXChanged
	}
	return fxPresets.Save(fxFile{1, &next})
}
