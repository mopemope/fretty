package library

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

const variableModel = `{"version":"0.5.4","sample_rate":48000,"architecture":"SlimmableContainer","config":{"submodels":[{"max_value":0.5,"model":` + model + `},{"max_value":1,"model":` + model + `}]}}`

func TestDraftSize(t *testing.T) {
	dir, p := fixture(t)
	path := filepath.Join(dir, "variable.nam")
	if err := os.WriteFile(path, []byte(variableModel), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Scan(dir)
	if err != nil || len(c.Entries) != 2 {
		t.Fatal(err)
	}
	fixed, variable := c.Entries[0], c.Entries[1]
	d := Draft{Preset: p}
	d.Rename("before")
	d.Rename("after")
	d.Undo(false)
	before := d.Preset.Rig
	for range 2 {
		if err := d.Apply("z", variable); err == nil || !strings.Contains(err.Error(), "Fixed-size") {
			t.Fatal("fixed selected with variable cursor", err)
		}
	}
	if d.Preset.Rig != before || d.Preset.Rig.Blocks[0].Size != "" || len(d.undo) != 1 || len(d.redo) != 1 {
		t.Fatal("rejected edit changed history")
	}
	d.Undo(true)
	if d.Preset.Name != "after" {
		t.Fatal("lost redo")
	}
	d.Undo(false)
	d.Undo(false)
	if d.Preset.Name != p.Name {
		t.Fatal("lost undo")
	}
	if err := d.Apply("+", variable); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"smallest", "full", "default"} {
		if err := d.Apply("z", fixed); err != nil {
			t.Fatal(err)
		}
		if d.Index != 1 || d.Preset.Rig.Blocks[1].Size != want || d.Preset.Rig.Blocks[0].Size != "" {
			t.Fatal("wrong selection", want)
		}
	}
	d.Undo(false)
	if d.Preset.Rig.Blocks[1].Size != "full" {
		t.Fatal("undo")
	}
	d.Undo(true)
	if d.Preset.Rig.Blocks[1].Size != "default" {
		t.Fatal("redo")
	}
}

func TestDraftSizeAssetFailure(t *testing.T) {
	_, p := fixture(t)
	d := Draft{Preset: p}
	b := p.Rig.Blocks[0]
	if err := os.WriteFile(b.File, []byte(variableModel), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Apply("z", Entry{}); err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatal("changed file", err)
	}
	if err := os.Remove(b.File); err != nil {
		t.Fatal(err)
	}
	if err := d.Apply("z", Entry{}); err == nil {
		t.Fatal("missing file")
	}
	if len(d.undo) != 0 || d.Preset.Rig != p.Rig {
		t.Fatal("mutated after failure")
	}
}

func TestDraftRejectsInvalidRigSize(t *testing.T) {
	dir, p := fixture(t)
	path := filepath.Join(dir, "bad.json")
	data := `{"schema_version":1,"name":"bad","input_db":0,"output_db":0,"blocks":[{"id":"amp","kind":"nam","file":"test.nam","size":"smallest","bypass":true}]}`
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	e := Entry{Path: path, Kind: "rig"}
	if err := e.inspect(); err != nil {
		t.Fatal(err)
	}
	d := Draft{Preset: p}
	for _, key := range []string{"+", "enter"} {
		if err := d.Apply(key, e); err == nil || !strings.Contains(err.Error(), "Fixed-size") {
			t.Fatal("invalid imported size", err)
		}
		if len(d.undo) != 0 || d.Preset.Rig != p.Rig {
			t.Fatal("invalid rig entered history")
		}
	}
}

func BenchmarkDraftSize(b *testing.B) {
	for _, tc := range []struct {
		name, data string
		rejected   bool
	}{{"fixed", model, true}, {"variable", variableModel, false}} {
		b.Run(tc.name, func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "size.nam")
			if err := os.WriteFile(path, []byte(tc.data), 0600); err != nil {
				b.Fatal(err)
			}
			e := Entry{Kind: "nam", Path: path}
			if err := e.inspect(); err != nil {
				b.Fatal(err)
			}
			p := config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{e.Block("amp")}}}
			b.ReportAllocs()
			for b.Loop() {
				d := Draft{Preset: p}
				if err := d.Apply("z", Entry{}); (err != nil) != tc.rejected {
					b.Fatal(err)
				}
			}
		})
	}
}
