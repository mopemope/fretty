package library

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestShowStorage(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	root := t.TempDir()
	c, err := Scan(root)
	if err != nil {
		t.Fatal(err)
	}
	s := &Session{Catalog: c}
	ref := Reference(filepath.Join(root, "guitar.rig"), strings.Repeat("a", 64))
	show := Show{Channel: 15, Programs: []Program{{127, ref}}, Bindings: []Binding{{Action: "Input", CC: 1, Low: -18, High: -6}}, Songs: []Song{{Name: "A", BPM: 99, Rig: ref, Tuning: TuningCount - 1}}}
	if err := s.SaveShow(show); err != nil {
		t.Fatal(err)
	}
	path, err := c.showPath()
	if err != nil {
		t.Fatal(err)
	}
	if stat, err := os.Stat(path); err != nil || stat.Mode().Perm()&0077 != 0 {
		t.Fatal("file not private")
	}
	b := &Session{Catalog: c}
	b.RestoreSelection()
	if b.ShowError != nil || !reflect.DeepEqual(b.Show, show) {
		t.Fatal(b.ShowError, b.Show)
	}
	other, err := Scan(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	x := &Session{Catalog: other}
	x.RestoreSelection()
	if len(x.Show.Programs) != 0 {
		t.Fatal("crossed library roots")
	}
	if err := os.WriteFile(path, []byte("invalid"), 0600); err != nil {
		t.Fatal(err)
	}
	bad := &Session{Catalog: c}
	bad.RestoreSelection()
	if bad.ShowError == nil || bad.SaveShow(show) == nil {
		t.Fatal("overwrote corrupt show")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "invalid" {
		t.Fatal("damaged prior file")
	}
}

func TestShowInvalid(t *testing.T) {
	ref := Reference("rig", strings.Repeat("f", 64))
	for _, bad := range []Show{
		{Channel: 16},
		{Bindings: []Binding{{Action: "Unknown"}}},
		{Bindings: []Binding{{Action: "Input", CC: 123}}},
		{Songs: []Song{{Name: "A", Rig: ref, BPM: 120, Scene: 1}}},
		{Songs: []Song{{Name: "A", Rig: ref, BPM: 120, Tuning: TuningCount}}},
		{Songs: []Song{{Name: "A", Rig: ref, BPM: 120, Scene: 4}}},
		{Songs: []Song{{Name: "\x1b", Rig: ref, BPM: 120}}},
		{Bindings: []Binding{{Action: "Input", Low: 1, High: -1}}},
		{Bindings: []Binding{{Action: "Input", CC: 5}, {Action: "Output", CC: 5}}},
		{Programs: []Program{{1, ref}, {1, ref}}},
		{Banks: []SceneBank{{Rig: ref, Chain: ref.Hash, Count: 1, Slots: [3]*Scene{{Name: "A"}}}}},
	} {
		if bad.validate() == nil {
			t.Fatal("invalid show", bad)
		}
	}
}
