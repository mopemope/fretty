package library

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"syscall"

	"github.com/mopemope/fretty/internal/dsp"
)

// Each slot has independent groups. The zero group is an empty preset.
type FXBank struct {
	Slots [6]dsp.FX
	Names [6]FXNames
}

type FXNames struct {
	Tremolo    string `json:"tremolo,omitzero"`
	Drive      string `json:"drive,omitzero"`
	Delay      string `json:"delay,omitzero"`
	Compressor string `json:"compressor,omitzero"`
	Chorus     string `json:"chorus,omitzero"`
}

type fxFile struct {
	Version int         `json:"version"`
	Slots   *[6]dsp.FX  `json:"slots"`
	Names   *[6]FXNames `json:"names,omitzero"`
}

func (b FXBank) validate() error {
	for i, slot := range b.Slots {
		n := b.Names[i]
		if n.Tremolo != "" && (!validLabel(n.Tremolo) || slot.Tremolo == (dsp.Tremolo{})) ||
			n.Drive != "" && (!validLabel(n.Drive) || slot.Drive == (dsp.Drive{})) ||
			n.Delay != "" && (!validLabel(n.Delay) || slot.Delay == (dsp.Delay{})) ||
			n.Compressor != "" && (!validLabel(n.Compressor) || slot.Compressor == (dsp.Compressor{})) ||
			n.Chorus != "" && (!validLabel(n.Chorus) || slot.Chorus == (dsp.Chorus{})) {
			return errors.New("invalid FX preset name")
		}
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
	if file.Slots == nil || !(file.Version == 1 && file.Names == nil || file.Version == 2 && file.Names != nil) {
		return FXBank{}, errors.New("invalid FX preset file")
	}
	bank := FXBank{Slots: *file.Slots}
	if file.Names != nil {
		bank.Names = *file.Names
	}
	if err := bank.validate(); err != nil {
		return FXBank{}, err
	}
	return bank, nil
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
	// Keep unnamed banks readable by the original preset manager.
	file := fxFile{Version: 1, Slots: &next.Slots}
	if next.Names != ([6]FXNames{}) {
		file.Version = 2
		file.Names = &next.Names
	}
	return fxPresets.Save(file)
}
