package library

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIRRateBeforeLoad(t *testing.T) {
	dir := t.TempDir()
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010044ac000088580100020010006461746102000000ff7f")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "cab.wav"), wav, 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Scan(dir)
	if err != nil || len(c.Entries) != 1 || c.Entries[0].SampleRate != 44100 {
		t.Fatal(c, err)
	}
	cab, err := ScanCabIR(t.Context(), dir)
	if err != nil || len(cab.Entries) != 0 || len(cab.Exclusions) != 1 || !strings.Contains(cab.Exclusions[0].Reason, "44100 Hz · need 48000 Hz") {
		t.Fatal(cab, err)
	}
}
