package library

import (
	"encoding/json/v2"
	"errors"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

// Drafts may be empty or have an incomplete split. They are never playback
// presets. Save and playback still perform their own asset validation.
type backup struct {
	Memory            config.GainMemory `json:"gain_memory,omitzero"`
	Version           int
	Name              string
	InputDB, OutputDB *int
	Index             int
	Rig               *dsp.Rig
}

const backupLimit = 1 << 20

// Pin the slot to the startup library. F5 changes the catalog, not the draft.
func (s *Session) EnableBackup() {
	if s.backupPath != "" || s.backupErr != nil {
		return
	}
	path, err := s.selectionPath()
	if err != nil {
		s.backupErr = err
		return
	}
	s.backupPath = strings.TrimSuffix(path, ".json") + ".draft"
}

func (s *Session) ClearBackup() error {
	if s.backupPath == "" {
		return nil
	}
	err := os.Remove(s.backupPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (s *Session) BackupDraft(d *Draft) error {
	if s.backupPath == "" {
		return s.backupErr
	}
	q := Clone(d.Preset)
	for i := range q.Rig.Blocks {
		b := &q.Rig.Blocks[i]
		b.Calibrate, b.SendCalibrated = false, false
		if u, err := url.Parse(b.Source); err != nil || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
			b.Source = ""
		}
	}
	data, err := json.Marshal(backup{
		Memory: q.GainMemory, Version: 1, Name: q.Name,
		InputDB: &q.InputDB, OutputDB: &q.OutputDB, Index: d.Index, Rig: q.Rig,
	})
	if err != nil {
		return err
	}
	if len(data) >= backupLimit {
		return errors.New("Draft too large")
	}
	return writeState(s.backupPath, data)
}

func (s *Session) ReadBackup() (config.Preset, int, error) {
	var empty config.Preset
	if s.backupPath == "" {
		return empty, 0, s.backupErr
	}
	bad := errors.New("Invalid draft format")
	info, err := os.Lstat(s.backupPath)
	if errors.Is(err, os.ErrNotExist) {
		return empty, 0, nil
	}
	if err != nil {
		return empty, 0, err
	}
	if !info.Mode().IsRegular() || info.Size() > backupLimit {
		return empty, 0, bad
	}
	f, err := os.Open(s.backupPath)
	if err != nil {
		return empty, 0, err
	}
	defer f.Close()
	var v backup
	valid := func(n *int) bool { return n != nil && *n >= dsp.MinGainDB && *n <= dsp.MaxGainDB }
	if err := json.UnmarshalRead(io.LimitReader(f, backupLimit+1), &v, json.RejectUnknownMembers(true)); err != nil {
		return empty, 0, bad
	}
	if v.Version != 1 || strings.TrimSpace(v.Name) == "" || !valid(v.InputDB) || !valid(v.OutputDB) ||
		v.Rig == nil || len(v.Rig.Blocks) > 8 || v.Index < 0 || v.Index >= max(1, len(v.Rig.Blocks)) ||
		v.Rig.Pitch.Validate() != nil || v.Rig.FX.Validate() != nil {
		return empty, 0, bad
	}
	for _, b := range v.Rig.Blocks {
		if !filepath.IsAbs(b.File) || b.ID == "" || (b.Kind != "nam" && b.Kind != "ir") || b.Calibrate || b.SendCalibrated {
			return empty, 0, bad
		}
	}
	return config.Preset{Name: v.Name, GainMemory: v.Memory, InputDB: *v.InputDB, OutputDB: *v.OutputDB, Rig: v.Rig}, v.Index, nil
}
