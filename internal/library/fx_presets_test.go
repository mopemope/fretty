package library

import (
	"errors"
	"os"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestFXBank(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var empty, first FXBank
	first[0] = dsp.FX{}.WithDefaults()
	first[0].Delay.Sync = "1/8."
	first[0].Delay.TimeMS = 441
	first[0].Compressor.Makeup = -6
	if err := SaveFXPresets(empty, first); err != nil {
		t.Fatal(err)
	}
	if err := SaveFXPresets(empty, empty); !errors.Is(err, ErrFXChanged) {
		t.Fatal("stale write", err)
	}
	bad := first
	bad[0].Chorus.Rate = 10
	if err := SaveFXPresets(first, bad); err == nil {
		t.Fatal("invalid rate")
	}
	if got, err := LoadFXPresets(); err != nil || got != first {
		t.Fatal(got, err)
	}
	path, err := fxPresets.path()
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"null", "{}", `{"version":2,"slots":[{},{},{},{},{},{}]}`, `{"version":1,"slots":[{}]}`, `{"version":1,"slots":[{"delay":{"time_ms":2100}},{},{},{},{},{}]}`} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadFXPresets(); err == nil {
			t.Fatal("accepted", data)
		}
		if err := SaveFXPresets(empty, first); !errors.Is(err, ErrFXChanged) {
			t.Fatal("overwrite", data, err)
		}
	}
}
