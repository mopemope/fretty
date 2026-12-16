package library

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

const model = `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"metadata":{"name":"Green","gear_make":"Test","modeled_by":"A","gear_type":"amp","tags":["Clean"],"license":"local","source":"https://example.org/test"},"weights":[1]}`

func fixture(t *testing.T) (string, config.Preset) {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.nam")
	if err := os.WriteFile(path, []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Scan(dir)
	if err != nil || len(c.Entries) != 1 {
		t.Fatal(c, err)
	}
	return dir, config.Preset{Name: "test", OutputDB: -18, Rig: &dsp.Rig{Gate: dsp.DefaultGate(), Blocks: []dsp.Block{c.Entries[0].Block("amp")}}}
}
func TestCatalog(t *testing.T) {
	dir, _ := fixture(t)
	if err := os.Symlink(dir, filepath.Join(dir, "cycle")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "test.wav"), []byte("bad"), 0600); err != nil {
		t.Fatal(err)
	}
	c, err := Scan(dir)
	if err != nil || c.Skipped != 1 || len(c.Entries) != 2 {
		t.Fatal(c, err)
	}
	if ids := c.Filter("green amp CLEAN test", false, false); len(ids) != 1 || c.Entries[ids[0]].Author != "A" {
		t.Fatal(ids)
	}
	c.Entries[1].Favorite = true
	c.Entries[1].Recent = 2
	if len(c.Filter("", true, false)) != 1 || c.Filter("", false, true)[0] != 1 {
		t.Fatal(c)
	}
}
func TestSaveAs(t *testing.T) {
	dir, p := fixture(t)
	p.Rig.FullScale = new(10.)
	p.Rig.Blocks[0].Calibrate = true
	if err := SaveAs(dir, "saved.json", p); err != nil {
		t.Fatal(err)
	}
	if !p.Rig.Blocks[0].Calibrate {
		t.Fatal("modified original")
	}
	path := filepath.Join(dir, "saved.json")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"weights", dir, "full_scale", `"calibrate":true`} {
		if bytes.Contains(data, []byte(v)) {
			t.Fatal(v)
		}
	}
	p.Name = "replacement"
	if err := SaveAs(dir, "saved.json", p); !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	q, err := config.LoadRig(path)
	if err != nil {
		t.Fatal(err)
	}
	b := q.Rig.Blocks[0]
	if q.Name != "test" || b.Author != "A" || b.License != "local" || b.Source != "https://example.org/test" || len(b.SHA256) != 64 {
		t.Fatal(q)
	}
	if _, err := q.Rig.Prepare(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.File, []byte(model+" "), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Rig.Prepare(); err == nil || !strings.Contains(err.Error(), "SHA256") {
		t.Fatal(err)
	}
	if err := os.Remove(b.File); err != nil {
		t.Fatal(err)
	}
	if _, err := Pin(q); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
