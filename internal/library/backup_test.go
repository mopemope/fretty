package library

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"os"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestDraftAfterDeletion(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s := &Session{Catalog: &Catalog{roots: []string{t.TempDir()}}}
	s.EnableBackup()
	d := Draft{Preset: config.Preset{Name: "Original", Rig: &dsp.Rig{}}}
	if err := s.BackupDraft(&d); err != nil {
		t.Fatal(err)
	}
	other := &Session{Catalog: s.Catalog}
	other.EnableBackup()
	if p, _, err := other.ReadBackup(); err != nil || p.Name != "Original" {
		t.Fatal(p, err)
	}
	if err := other.ClearBackup(); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := s.BackupDraft(&d); !errors.Is(err, ErrStateChanged) {
			t.Fatal("recreated discarded draft", err)
		}
	}
	d.Preset.Name = "Next"
	if err := other.BackupDraft(&d); err != nil {
		t.Fatal("delete did not reset revision", err)
	}
	if err := s.ClearBackup(); !errors.Is(err, ErrStateChanged) {
		t.Fatal("cleared replacement draft", err)
	}
	if p, _, err := s.ReadBackup(); err != nil || p.Name != "Next" {
		t.Fatal(p, err)
	}
}

func TestDraftKeepsSelectionError(t *testing.T) {
	s := saveTestOpen(t, saveTestCatalog(t), true)
	s.EnableBackup()
	failure := errors.New("selection failed")
	s.writer.save = func(*Session) error { return failure }
	s.RememberHelpPage(2)
	if err := s.QueueSelection(); err != nil {
		t.Fatal(err)
	}
	d := Draft{Preset: config.Preset{Name: "New Rig", Rig: &dsp.Rig{}}}
	if err := s.BackupDraft(&d); err != nil {
		t.Fatal(err)
	}
	if err := s.SelectionError(); !errors.Is(err, failure) || !s.selection.dirty {
		t.Fatal("draft swallowed pending selection failure", err)
	}
}

func TestDraftRecoveryRequiredFields(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	s := &Session{Catalog: &Catalog{roots: []string{t.TempDir()}}}
	s.EnableBackup()
	// Empty drafts and explicit zero gains are valid while editing.
	d := Draft{Preset: config.Preset{Name: "New Rig", Rig: &dsp.Rig{}}}
	if err := s.BackupDraft(&d); err != nil {
		t.Fatal(err)
	}
	if p, index, err := s.ReadBackup(); err != nil || index != 0 || p.Rig == nil || p.InputDB != 0 || p.OutputDB != 0 {
		t.Fatal(p, index, err)
	}
	data, err := os.ReadFile(s.backupPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"InputDB", "OutputDB", "Rig"} {
		t.Run(field, func(t *testing.T) {
			var fields map[string]jsontext.Value
			if err := json.Unmarshal(data, &fields); err != nil {
				t.Fatal(err)
			}
			delete(fields, field)
			for _, mode := range []string{"missing", "null"} {
				if mode == "null" {
					fields[field] = jsontext.Value("null")
				}
				bad, err := json.Marshal(fields)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(s.backupPath, bad, 0600); err != nil {
					t.Fatal(err)
				}
				if p, _, err := s.ReadBackup(); err == nil || p.Rig != nil {
					t.Errorf("offered recovery with %s %s", mode, field)
				}
			}
		})
	}
}
