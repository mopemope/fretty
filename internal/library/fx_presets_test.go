package library

import (
	"encoding/json/v2"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestFXBank(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	var empty, first FXBank
	first.Slots[0] = dsp.FX{}.WithDefaults()
	first.Slots[0].Delay.Sync = "1/8."
	first.Slots[0].Delay.TimeMS = 441
	first.Slots[0].Compressor.Makeup = -6
	first.Slots[0].Compressor.Smooth = true
	first.Slots[0].Chorus.Width = 85
	if err := SaveFXPresets(empty, first); err != nil {
		t.Fatal(err)
	}
	if err := SaveFXPresets(empty, empty); !errors.Is(err, ErrFXChanged) {
		t.Fatal("stale write", err)
	}
	bad := first
	bad.Slots[0].Chorus.Rate = 10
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

func TestNamedFXBank(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	path, err := fxPresets.path()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		t.Fatal(err)
	}
	legacy := `{"version":1,"slots":[{"delay":{"enabled":true,"time_ms":401,"sync":"1/8.","feedback":0.3,"mix":0.25,"pre":false}},{},{},{},{},{}]}`
	if err := os.WriteFile(path, []byte(legacy), 0600); err != nil {
		t.Fatal(err)
	}
	old, err := LoadFXPresets()
	if err != nil || old.Slots[0].Delay.TimeMS != 401 {
		t.Fatal(old, err)
	}
	named := old
	named.Names[0].Delay = "夕暮れ"
	if err := SaveFXPresets(old, named); err != nil {
		t.Fatal(err)
	}
	if err := SaveFXPresets(old, FXBank{}); !errors.Is(err, ErrFXChanged) {
		t.Fatal("stale rename", err)
	}
	for _, n := range []FXNames{{Delay: "a\nb"}, {Delay: "   "}, {Chorus: "No chorus"}, {Delay: strings.Repeat("x", 97)}} {
		bad := named
		bad.Names[0] = n
		if err := SaveFXPresets(named, bad); err == nil {
			t.Fatal("invalid label", n)
		}
	}
	if got, err := LoadFXPresets(); err != nil || got != named {
		t.Fatal(got, err)
	}
	if err := SaveFXPresets(named, old); err != nil {
		t.Fatal(err)
	}
	// A build that predates naming rejects unknown fields, even empty names.
	var original struct {
		Version int       `json:"version"`
		Slots   [6]dsp.FX `json:"slots"`
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &original, json.RejectUnknownMembers(true)); err != nil || original.Version != 1 || original.Slots != old.Slots {
		t.Fatal("clearing the last name did not restore version 1", original, err)
	}
}
