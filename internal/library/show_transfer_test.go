package library

import (
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func saveShowAndSlots(t *testing.T, dir string) *Catalog {
	t.Helper()
	c, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	s := Session{Catalog: c}
	e := c.Entries[saveTestIndex(t, &s, "rig")]
	if err := s.SaveShow(Show{Songs: []Song{{Name: "Intro", BPM: 120, Rig: Reference(e.Path, e.Hash)}}}); err != nil {
		t.Fatal(err)
	}
	if err := s.AssignRigSlot(0, e); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveSelection(); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestShowRestoreBindsPreviewToBackup(t *testing.T) {
	for _, part := range []string{"show", "slots"} {
		t.Run(part, func(t *testing.T) {
			t.Setenv("XDG_STATE_HOME", t.TempDir())
			src, dst := t.TempDir(), t.TempDir()
			for _, dir := range []string{src, dst} {
				writeBackupFixture(t, filepath.Join(dir, "test.nam"), []byte(model))
				// An unpinned Rig keeps its local revision when the model changes.
				writeBackupFixture(t, filepath.Join(dir, "amp.json"), []byte(`{"schema_version":1,"name":"Amp","input_db":0,"output_db":-18,"blocks":[{"id":"amp","kind":"nam","file":"test.nam"}]}`))
			}
			c := saveShowAndSlots(t, src)
			dest, err := Scan(dst)
			if err != nil {
				t.Fatal(err)
			}
			path := dest.showPath
			if part == "slots" {
				path = dest.selectionPath
			}
			state, err := path()
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(t.TempDir(), "backup.json")
			preview := func() string {
				t.Helper()
				var out strings.Builder
				if err := dest.RestoreShow(file, "", &out); err != nil {
					t.Fatal(err)
				}
				_, token, ok := strings.Cut(out.String(), "--apply ")
				if !ok || strings.TrimSpace(token) == "" {
					t.Fatal(out.String())
				}
				return strings.TrimSpace(token)
			}
			if err := c.BackupShow(file, part == "slots"); err != nil {
				t.Fatal(err)
			}
			old := preview()
			// Re-export after moving a revised model to both machines. The
			// portable reference changes, but the resolved local rows are identical.
			revised := strings.Replace(model, `"weights":[1]`, `"weights":[0.5]`, 1)
			for _, dir := range []string{src, dst} {
				writeBackupFixture(t, filepath.Join(dir, "test.nam"), []byte(revised))
			}
			if err := c.BackupShow(file+".new", part == "slots"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(file+".new", file); err != nil {
				t.Fatal(err)
			}
			if err := dest.RestoreShow(file, old, io.Discard); err == nil || !strings.Contains(err.Error(), "repeat --check") {
				t.Fatalf("expected stale preview rejection, got %v", err)
			}
			if _, err := os.Stat(state); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("unexpected destination after stale apply", err)
			}
			if err := dest.RestoreShow(file, preview(), io.Discard); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestAmpToneShowCompatibility(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir, p := fixture(t)
	if err := SaveAs(dir, "test.json", p); err != nil {
		t.Fatal(err)
	}
	c, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	// Portable reference exported by develop (b72c49c) before amp tone.
	// Both Show and slot backups must still resolve an unchanged Rig.
	ref := RigRef{fileKey("test.json"), "d718c05e56a9bce8576e8624e900fcf3309b49ac690221e09cfeafffe969e1da"}
	for _, b := range []showBackup{
		{Format: showBackupFormat, Version: 1, Show: &Show{Songs: []Song{{Name: "Test", Rig: ref, BPM: 120}}}},
		{Format: showBackupFormat, Version: 1, Slots: &[RigSlotCount]rigSlot{rigSlot(ref)}},
	} {
		file := filepath.Join(t.TempDir(), "legacy.json")
		data, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		var preview strings.Builder
		if err := c.RestoreShow(file, "", &preview); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(preview.String(), "cannot verify inactive amp") || !strings.Contains(preview.String(), "--apply ") {
			t.Fatal(preview.String())
		}
	}
}
