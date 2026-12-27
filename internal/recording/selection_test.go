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
	bad := filepath.Join(dir, "20261224T123457Z-aabbccddeeff.di.wav")
	for _, sample := range [][]byte{{0, 0, 0xc0, 0x7f}, {0, 0, 0x80, 0x7f}, {0, 0, 0x80, 0xff}} {
		if err := os.WriteFile(bad, append(h[:], sample...), 0600); err != nil {
			t.Fatal(err)
		}
		if err := SelectDI(bad); err != DIChanged {
			t.Error("accepted non-finite DI", err)
		}
		if got, _, err := SelectedDI(id); err != nil || got != id {
			t.Fatal("lost previous selection", got, err)
		}
	}
	list, err := Recent(1)
	if err != nil || len(list) != 1 || list[0].Path != bad {
		t.Fatal(list, err)
	}
	// Allow a filesystem clock tick, then repair in place and restore mtime.
	// The old list must still be rejected.
	time.Sleep(15 * time.Millisecond)
	if err := os.WriteFile(bad, append(h[:], 0, 0, 0, 63), 0600); err != nil {
		t.Fatal(err)
	}
	mtime := list[0].info.ModTime()
	if err := os.Chtimes(bad, mtime, mtime); err != nil {
		t.Fatal(err)
	}
	if err := list[0].SelectDI(); err != DIChanged {
		t.Fatal("accepted edited DI", err)
	}
	root, err := selectionRoot()
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	if err := publishSelection(root, selection{Name: filepath.Base(bad)}, list[0].info); err != DIChanged {
		t.Fatal("published a stale selection", err)
	}
	if got, _, err := SelectedDI(id); err != nil || got != id {
		t.Fatal("lost previous choice after stale selection", err)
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
