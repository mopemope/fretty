package library

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestSceneAmpStageCheck(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	dir, p := fixture(t)
	p.Rig.Blocks[0].Role = "pedal"
	if err := SaveAs(dir, "pedal.json", p); err != nil {
		t.Fatal(err)
	}
	c, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	e := c.Entries[0]
	if e.Kind != "rig" {
		t.Fatal(e)
	}
	ready, err := e.PrepareRig(nil)
	if err != nil {
		t.Fatal(err)
	}
	ref := Reference(e.Path, e.Hash)
	bank := SceneBank{Rig: ref, Chain: SceneChain(ready.Preset.Rig), Count: 1}
	for i := range bank.Slots {
		bank.Slots[i] = &Scene{Name: "Test", Edit: ready.Mono.Settings()}
	}
	bank.Slots[0].Edit.Blocks[0].AmpTone.Presence = 2
	bank.Slots[2].Edit.Blocks[0].AmpGain.DB = 3
	s := Session{Catalog: c}
	show := Show{Banks: []SceneBank{bank}, Songs: []Song{
		{Name: "Invalid", Rig: ref, BPM: 120, Scene: 1},
		{Name: "Valid", Rig: ref, BPM: 120, Scene: 2},
	}}
	if err := s.SaveShow(show); err != nil {
		t.Fatal(err)
	}
	report := c.CheckSavedShow(true)
	if len(report.Songs) != 2 || report.Songs[0].Err == nil || report.Songs[1].Err != nil {
		t.Fatalf("wrong song checks: %+v", report)
	}
	bank.Slots[0].Edit.Blocks[0].AmpTone = dsp.AmpTone{}
	if err := s.SaveShow(show); err != nil {
		t.Fatal(err)
	}
	report = c.CheckSavedShow(true)
	if len(report.ShowRefs) != 1 || report.ShowRefs[0].Err == nil || !strings.Contains(report.ShowRefs[0].Err.Error(), "Scene C") {
		t.Fatalf("unchecked unused scene: %+v", report.ShowRefs)
	}
	if err := c.BackupShow(filepath.Join(t.TempDir(), "show.json"), false); err == nil {
		t.Fatal("backed up a scene with amp gain on a pedal")
	}
}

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
		{Bindings: []Binding{{Action: "Amp Gain", Low: -13}}},
		{Bindings: []Binding{{Action: "Delay Mix", Low: -1, High: 50}}},
		{Bindings: []Binding{{Action: "Chorus Mix", High: 101}}},
		{Bindings: []Binding{{Action: "Delay Mix", Toggle: true}}},
		{Bindings: []Binding{{Action: "Tremolo Depth", Toggle: true}}},
		{Bindings: []Binding{{Action: "Drive Mix", High: 101}}},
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
