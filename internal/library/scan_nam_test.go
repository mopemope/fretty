package library

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestScanNAMSkipsOtherAssets(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{"bad.toml": "[", "broken.json": "{", "ONE.NAM": "{}", "ignored.wav": ""} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// More than the entire byte budget, within the entry count and IR size limits.
	wav := filepath.Join(root, "ignored.wav")
	if err := os.Truncate(wav, 1<<20); err != nil {
		t.Fatal(err)
	}
	for i := range MaxBytes >> 20 {
		if err := os.Link(wav, filepath.Join(root, fmt.Sprintf("%d.wav", i))); err != nil {
			t.Fatal(err)
		}
	}
	c, err := ScanNAM(root)
	if err != nil || c.Skipped != 0 || len(c.Entries) != 1 || c.Entries[0].Name != "ONE.NAM" || c.Entries[0].Hash == "" {
		t.Fatal(c, err)
	}
}
