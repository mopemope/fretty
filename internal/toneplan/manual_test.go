package toneplan

import (
	"bytes"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/mopemope/fretty.go/internal/assetcredit"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestManualImportBackup(t *testing.T) {
	cfg := config.Config{RigDir: t.TempDir(), AssetDirs: config.AssetDirs{ModelDir: t.TempDir(), IRDir: t.TempDir()}}
	wav, _ := hex.DecodeString("524946462600000057415645666d7420100000000100010080bb000000770100020010006461746102000000ff7f")
	ir := filepath.Join(t.TempDir(), "cab.wav")
	if err := os.WriteFile(ir, wav, 0600); err != nil {
		t.Fatal(err)
	}
	credits := []Credit{{"Amp maker", "https://tone3000.com/tones/amp", "Test only"}, {"Cab maker", "https://tone3000.com/tones/cab", "Local only"}}
	var hashes []string
	for i, path := range []string{"../nam/testdata/synthetic.nam", ir} {
		r := Import(cfg, path, credits[i])
		if r.Count != 1 {
			t.Fatal(r)
		}
		hashes = append(hashes, r.Assets[0].SHA)
	}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	d := library.Draft{Preset: config.Preset{Name: "manual", OutputDB: -18, Rig: &dsp.Rig{Gate: dsp.DefaultGate()}}}
	nam := c.TonePacks("nam")[0].Entries[0]
	cab := c.TonePacks("ir")[0].Entries[0]
	if err := d.Apply("+", nam); err != nil {
		t.Fatal(err)
	}
	p, err := d.PackCandidate(library.PackEdit{Entry: cab, StageID: d.Preset.Rig.Blocks[0].ID, Add: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := library.SaveAs(cfg.RigDir, "manual.json", p); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "refs.json")
	if err := library.BackupRigs(cfg, "", backup); err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "restored")
	if _, err := library.RestoreRigs(cfg.AssetDirs, backup, dst); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{cfg.RigDir, dst} {
		got, err := config.LoadRig(filepath.Join(dir, "manual.json"))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Rig.Blocks) != 2 {
			t.Fatal(got)
		}
		for i, b := range got.Rig.Blocks {
			if (Credit{b.Author, b.Source, b.License}) != credits[i] || b.SHA256 != hashes[i] {
				t.Fatal(b)
			}
		}
	}
	d.Preset = p
	old := &d.Preset.Rig.Blocks[1]
	old.Author = "Hand edited"
	next, err := d.PackCandidate(library.PackEdit{Entry: cab, StageID: old.ID})
	if err != nil || next.Rig.Blocks[1].Author != old.Author {
		t.Fatal(err, next)
	}
}

func TestManualReceiptChanges(t *testing.T) {
	dir, c, _ := fixture(t)
	e := c.Entries[0]
	file := e.Path + ".credit"
	if e.CreditState != assetcredit.Verified {
		t.Fatal(e)
	}
	if err := os.Rename(file, file+".copy"); err != nil {
		t.Fatal(err)
	}
	if r := Search(c, Query{}); r.Code != Changed.Error() {
		t.Fatal(r)
	}
	check := func(state assetcredit.State) {
		t.Helper()
		scan, err := library.Scan(dir)
		if err != nil || len(scan.Entries) != 1 || scan.Entries[0].CreditState != state || scan.Entries[0].Block("amp").Author != "" {
			t.Fatal(scan, err)
		}
		if r := Search(scan, Query{}); (r.Code == Changed.Error()) != (state == assetcredit.Invalid) {
			t.Fatal(r)
		}
	}
	check(assetcredit.Missing)
	if err := os.Symlink(file+".copy", file); err != nil {
		t.Fatal(err)
	}
	check(assetcredit.Invalid)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(file + ".copy")
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range [][]byte{[]byte("{"), make([]byte, MaxJSON+1), bytes.Replace(data, []byte("{"), []byte(`{"unknown":true,`), 1), bytes.Replace(data, []byte("tone3000.com"), []byte("example.org"), 1)} {
		if err := os.WriteFile(file, b, 0600); err != nil {
			t.Fatal(err)
		}
		check(assetcredit.Invalid)
	}
}

func TestManualSameName(t *testing.T) {
	_, c, _ := fixture(t)
	e := c.Entries[0]
	dir := t.TempDir()
	other := filepath.Join(dir, filepath.Base(e.Path))
	for _, suffix := range []string{"", ".credit"} {
		data, err := os.ReadFile(e.Path + suffix)
		if err != nil {
			t.Fatal(err)
		}
		if suffix == "" {
			data = append(data, ' ')
		}
		if err := os.WriteFile(other+suffix, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	scan, err := library.Scan(dir)
	if err != nil || len(scan.Entries) != 1 {
		t.Fatal(err)
	}
	got := scan.Entries[0]
	if got.Hash == e.Hash || got.Author != "" || got.CreditState != assetcredit.Invalid {
		t.Fatal(got)
	}
	if r := Search(scan, Query{}); r.Code != Changed.Error() {
		t.Fatal(r)
	}
}
