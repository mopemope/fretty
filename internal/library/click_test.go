package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestClickSettings(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", "relative")
	if got, err := LoadClick(-18); err != nil || got != (ClickSettings{BPM: 120, GainDB: -18, DrumGainDB: -18}) {
		t.Fatal(got, err)
	}
	path := filepath.Join(home, ".local", "state", "fretty", "click.json")
	for _, want := range []ClickSettings{
		{BPM: 40, GainDB: -60},
		{BPM: 240, GainDB: 12, DrumGainDB: -60, Pattern: 3, CountIn: true},
		{BPM: 137, Meter: "6/8"},
		{BPM: 105, Pattern: 11, Kit: 4},
		{BPM: 120, Pattern: 12},
		{BPM: 96, Pattern: 15, Kit: 4, CountIn: true},
	} {
		if err := want.Save(); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadClick(-18); err != nil || got != want {
			t.Fatal(got, err)
		}
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
	if err := os.WriteFile(path, []byte(`{"bpm":132,"gain_db":-11,"count_in":true}`), 0600); err != nil {
		t.Fatal(err)
	}
	if got, err := LoadClick(-18); err != nil || got != (ClickSettings{BPM: 132, GainDB: -11, DrumGainDB: -11, CountIn: true}) {
		t.Fatal(got, err)
	}
	if err := (ClickSettings{BPM: 120, DrumGainDB: 13}).Save(); err == nil {
		t.Fatal("saved invalid drum level")
	}
	for _, data := range []string{
		`{"bpm":120,"gain_db":0,"meter":"7/8"}`,
		`{"bpm":120,"gain_db":0,"drum_gain_db":-61}`,
		`{"bpm":120,"gain_db":0,"drum_gain_db":null}`,
		"{", `{"bpm":120}`, `{"bpm":120,"gain_db":null}`, `{"bpm":120,"gain_db":0,"pattern":16}`, `{"bpm":120,"gain_db":0,"kit":5}`, `{"bpm":241,"gain_db":0}`, `{"bpm":100,"gain_db":13}`, strings.Repeat(" ", 1025),
	} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if got, err := LoadClick(6); err == nil || got != (ClickSettings{BPM: 120}) {
			t.Fatal(got, err)
		}
	}
}

func TestClickSaveFailure(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_STATE_HOME", dir)
	if err := os.WriteFile(filepath.Join(dir, "fretty"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := DefaultClick(0).Save(); err == nil {
		t.Fatal("missing write error")
	}
}
