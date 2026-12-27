package library

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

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
