package library

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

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
