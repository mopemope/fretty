package recording

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSelectionDI(t *testing.T) {
	base := t.TempDir()
	t.Setenv("XDG_DATA_HOME", base)
	dir, _ := recordingsDir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(base, 0700); err != nil {
		t.Fatal(err)
	}
	name := filepath.Join(dir, "20261224T123456Z-aabbccddeeff.di.wav")
	h := diHeader(4)
	write := func(x byte) {
		if err := os.WriteFile(name, append(h[:], 0, 0, x, 63), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(0)
	if err := SelectDI(name); err != nil {
		t.Fatal(err)
	}
	if takes, err := recent(1, 1); err != nil || len(takes) != 1 {
		t.Fatal(takes, err)
	}
	if _, err := recent(1, 0); err == nil {
		t.Fatal("directory limit ignored")
	}
	id, x, err := SelectedDI("")
	if err != nil || len(x) != 1 || x[0] != .5 || id == "" {
		t.Fatal(err, id, x)
	}
	write(1)
	if _, _, err := SelectedDI(id); err != DIChanged {
		t.Fatal(err)
	}
	if err := SelectDI(name); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SelectedDI(id); err != DIChanged {
		t.Fatal(err)
	}
	path := filepath.Join(dir, selectionFile)
	data, _ := os.ReadFile(path)
	var state selection
	if err := json.Unmarshal(data, &state); err != nil {
		t.Fatal(err)
	}
	state.Until = time.Now().Unix() - 1
	data, _ = json.Marshal(state)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SelectedDI(""); err != DIExpired {
		t.Fatal(err)
	}
	if err := ClearDI(); err != nil {
		t.Fatal(err)
	}
	if _, _, err := SelectedDI(""); err != DINone {
		t.Fatal(err)
	}
	if err := os.Link(name, name+".link"); err != nil {
		t.Fatal(err)
	}
	if SelectDI(name) == nil {
		t.Fatal("accepted linked file")
	}
}
