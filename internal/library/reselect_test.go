package library

import (
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestReselectSavedStage(t *testing.T) {
	dir := t.TempDir()
	wav, err := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff7f")
	if err != nil {
		t.Fatal(err)
	}
	writeBackupFixture(t, filepath.Join(dir, "cab.wav"), wav)
	writeBackupFixture(t, filepath.Join(dir, "variable.nam"), []byte(variableModel))
	c, err := Scan(dir)
	if err != nil || len(c.Entries) != 2 {
		t.Fatal(c, err)
	}
	cab, nam := c.Entries[0], c.Entries[1]
	blocks := []dsp.Block{nam.Block("drive"), nam.Block("head"), cab.Block("speaker")}
	blocks[0].Role, blocks[1].Role, blocks[2].Role = "pedal", "amp_head", "cab"
	blocks[0].Size, blocks[1].Size = "smallest", "smallest"
	for i := range blocks {
		blocks[i].ToneAsset, blocks[i].Author = true, "Saved author"
	}
	p := config.Preset{Name: "Lead", Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: blocks}}
	rigs := filepath.Join(dir, "rigs")
	if err := os.Mkdir(rigs, 0700); err != nil {
		t.Fatal(err)
	}
	if err := SaveAs(rigs, "lead.toml", p); err != nil {
		t.Fatal(err)
	}
	loaded, err := config.LoadRig(filepath.Join(rigs, "lead.toml"))
	if err != nil {
		t.Fatal(err)
	}
	for i, entry := range []Entry{nam, nam, cab} {
		stage := loaded.Rig.Blocks[i]
		t.Run(stage.ID, func(t *testing.T) {
			d := Draft{Preset: loaded, Index: i}
			if err := d.Apply("enter", entry); err != nil || d.Preset.Rig != loaded.Rig || len(d.undo) != 0 {
				t.Errorf("reselection edited the draft: %v", err)
			}
			candidate, err := (Draft{Preset: loaded}).PackCandidate(PackEdit{StageID: stage.ID, Entry: entry})
			if err != nil {
				t.Fatal(err)
			}
			if got := candidate.Rig.Blocks[i]; !reflect.DeepEqual(got, stage) {
				t.Errorf("folder variant changed stage: file %q role %q size %q author %q", got.File, got.Role, got.Size, got.Author)
			}
			var ready *Ready
			switch stage.Role {
			case "amp_head":
				ready, err = PrepareAmpEdit(loaded, i, entry)
			case "pedal":
				ready, err = PreparePedalEdit(loaded, i, entry, false)
			case "cab":
				ready, err = PrepareCabEdit(loaded, i, entry)
			}
			if err != nil {
				t.Fatal(err)
			}
			if got := ready.Preset.Rig.Blocks[i]; !reflect.DeepEqual(got, stage) {
				t.Errorf("chooser changed stage: file %q role %q size %q author %q", got.File, got.Role, got.Size, got.Author)
			}
		})
	}
}

func TestReselectPackMissingCredits(t *testing.T) {
	_, p := fixture(t)
	b := &p.Rig.Blocks[0]
	b.Author, b.Source, b.License = "", "", ""
	e := Entry{Kind: b.Kind, Path: b.File, Hash: b.SHA256, Author: "Catalog author"}
	d := Draft{Preset: p}
	next, err := d.PackCandidate(PackEdit{Entry: e, StageID: b.ID})
	if err != nil {
		t.Fatal(err)
	}
	if next.Rig.Blocks[0].Author != e.Author || b.Author != "" {
		t.Fatal("missing credit should be filled only in the candidate")
	}
}

func TestReselectPackWithoutCorrection(t *testing.T) {
	_, p := fixture(t)
	b := &p.Rig.Blocks[0]
	b.Normalize, b.Calibrate, b.Role = true, true, "amp_head"
	e := Entry{Kind: b.Kind, Path: b.File, Hash: b.SHA256}
	d := Draft{Preset: p}
	edit := PackEdit{Entry: e, StageID: b.ID}
	if _, err := d.PackCandidate(edit); err == nil {
		t.Fatal("skipped correction check on reselection")
	}
	edit.WithoutCorrection = true
	next, err := d.PackCandidate(edit)
	if err != nil {
		t.Fatal(err)
	}
	got := next.Rig.Blocks[0]
	if got.Normalize || got.Calibrate || got.Role != b.Role || !b.Normalize || !b.Calibrate {
		t.Fatal("correction override changed the original or lost the role")
	}
}

func TestCabEditInvalidSelection(t *testing.T) {
	_, p := fixture(t)
	b := p.Rig.Blocks[0]
	nam := Entry{Kind: b.Kind, Path: b.File, Hash: b.SHA256}
	if _, err := PrepareCabEdit(config.Preset{}, -1, nam); err == nil {
		t.Fatal("missing Rig accepted")
	}
	if _, err := PrepareCabEdit(p, -1, nam); err == nil {
		t.Fatal("NAM inserted as an IR")
	}
	p.Rig.Blocks = append(p.Rig.Blocks, dsp.Block{Kind: "ir", Role: "room", ID: "tail"})
	if _, err := PrepareCabEdit(p, 1, Entry{}); err == nil {
		t.Fatal("removed a room IR as a cabinet")
	}
}

func TestReselectResolvesPhysicalParent(t *testing.T) {
	dir, p := fixture(t)
	b := &p.Rig.Blocks[0]
	b.Role, b.Size = "amp_head", "full"
	e := Entry{Kind: "nam", Path: b.File, Hash: strings.ToUpper(b.SHA256)}
	writeBackupFixture(t, filepath.Join(dir, "other", "test.nam"), []byte(model))
	if err := os.Mkdir(filepath.Join(dir, "other", "child"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("other/child", filepath.Join(dir, "link")); err != nil {
		t.Fatal(err)
	}
	b.File = dir + "/link/../test.nam"
	d := Draft{Preset: p}
	if err := d.Apply("enter", e); err != nil || d.Preset.Rig.Blocks[0].Role != "" {
		t.Fatal("different file with identical bytes retained the old role", err)
	}
	e.Path = filepath.Join(dir, "other", "test.nam")
	d = Draft{Preset: p}
	if err := d.Apply("enter", e); err != nil || d.Preset.Rig != p.Rig {
		t.Fatal("same physical parent lost the saved role", err)
	}
}
