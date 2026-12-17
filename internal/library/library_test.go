package library

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"slices"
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
func TestSavedStageSnapshot(t *testing.T) {
	dir, p := fixture(t)
	c, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	b := &p.Rig.Blocks[0]
	b.Author = "Rig author"
	if err := SaveAs(dir, "saved.json", p); err != nil {
		t.Fatal(err)
	}
	if err := c.IncludeSaved("saved.json"); err != nil {
		t.Fatal(err)
	}
	want := SavedStage{Path: b.File, Kind: "nam", Author: "Rig author", Source: "https://example.org/test", License: "local", SHA256: c.Entries[0].Hash}
	if !slices.Equal(c.Entries[1].Stages, []SavedStage{want}) {
		t.Fatal(c.Entries[1].Stages)
	}
	if err := os.Remove(b.File); err != nil {
		t.Fatal(err)
	}
	c, err = Scan(dir)
	if err != nil || len(c.Entries) != 1 || !slices.Equal(c.Entries[0].Stages, []SavedStage{want}) {
		t.Fatal(c, err)
	}
}

func TestSaveAs(t *testing.T) {
	dir, p := fixture(t)
	p.Rig.FullScale = new(10.)
	p.Rig.Pitch = dsp.Pitch{Semitones: -7, Mix: .75}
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
	if q.Rig.Pitch != p.Rig.Pitch {
		t.Fatal(q.Rig.Pitch)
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
	if _, err := q.Rig.Prepare(); err == nil || !strings.HasPrefix(err.Error(), "1段目 NAM 変更") || !strings.Contains(err.Error(), "SHA256") {
		t.Fatal(err)
	}
	if err := os.Remove(b.File); err != nil {
		t.Fatal(err)
	}
	if _, err := Pin(q); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func TestDraftHistory(t *testing.T) {
	dir, p := fixture(t)
	c, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	d := Draft{Preset: p}
	apply := func(k string) {
		t.Helper()
		if err := d.Apply(k, c.Entries[0]); err != nil {
			t.Fatal(err)
		}
	}
	apply("d")
	apply("h")
	if err := d.Apply("z", c.Entries[0]); err == nil {
		t.Fatal("fixed size")
	}
	b := d.Preset.Rig.Blocks
	if b[0].ID == b[1].ID || b[1].ID != "amp" || b[0].Size != "" || len(p.Rig.Blocks) != 1 || p.Rig.Blocks[0].Size != "" {
		t.Fatal(b)
	}
	apply("x")
	d.Undo(false)
	if len(d.Preset.Rig.Blocks) != 2 {
		t.Fatal("undo")
	}
	d.Undo(true)
	if len(d.Preset.Rig.Blocks) != 1 {
		t.Fatal("redo")
	}
	d.Rename("other")
	d.Undo(false)
	if d.Preset.Name != p.Name {
		t.Fatal("rename")
	}
	apply("enter")
	for range 7 {
		apply("+")
	}
	if err := d.Apply("d", Entry{}); err == nil {
		t.Fatal("ninth block")
	}
}

func TestSaveNoClobber(t *testing.T) {
	dir, p := fixture(t)
	if err := SaveAs(dir, "../bad.json", p); err == nil {
		t.Fatal("outside root")
	}
	bad := Clone(p)
	bad.Rig.Blocks[0].Source = "https://example.org/?token=secret"
	if err := SaveAs(dir, "bad.json", bad); err == nil {
		t.Fatal("query")
	}
	results := make(chan error, 2)
	for range 2 {
		go func() { results <- SaveAs(dir, "same.json", p) }()
	}
	a, b := <-results, <-results
	if !(a == nil && errors.Is(b, os.ErrExist) || b == nil && errors.Is(a, os.ErrExist)) {
		t.Fatal(a, b)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != 2 {
		t.Fatal(entries, err)
	}
}

func TestChangedRig(t *testing.T) {
	dir, p := fixture(t)
	if err := SaveAs(dir, "mine.json", p); err != nil {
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
	d := Draft{Preset: p}
	if err := d.Apply("enter", e); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(e.Path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(e.Path, bytes.Replace(data, []byte(`"test"`), []byte(`"changed"`), 1), 0600); err != nil {
		t.Fatal(err)
	}
	if err := d.Apply("enter", e); err == nil || !strings.HasPrefix(err.Error(), "Rig 変更") || d.Preset.Name != "test" {
		t.Fatal("changed Rig", err)
	}
	if err := os.Remove(e.Path); err != nil {
		t.Fatal(err)
	}
	if err := d.Apply("enter", e); !errors.Is(err, os.ErrNotExist) || !strings.HasPrefix(err.Error(), "Rig 見つかりません") || d.Preset.Name != "test" {
		t.Fatal("missing Rig", err)
	}
}

func TestBoundedScan(t *testing.T) {
	dir := t.TempDir()
	deep := dir
	for range MaxDepth + 1 {
		deep = filepath.Join(deep, "d")
	}
	if err := os.MkdirAll(deep, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(deep, "deep.nam"), []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(filepath.Join(dir, "large.wav"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.Truncate(1<<20 + 1); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	c, err := Scan(dir)
	if err != nil || len(c.Entries) != 0 || c.Skipped != 2 {
		t.Fatal(c, err)
	}
}

func TestSaveRejectsNonFiniteOutput(t *testing.T) {
	dir, p := fixture(t)
	b := &p.Rig.Blocks[0]
	b.SHA256 = ""
	b.InDB, b.OutDB = 12, 12
	p.OutputDB = 0
	if err := os.WriteFile(b.File, []byte(strings.Replace(model, "[1]", "[3e38]", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := SaveAs(dir, "bad.json", p); err == nil {
		t.Fatal("saved unusable rig")
	}
	if _, err := os.Stat(filepath.Join(dir, "bad.json")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

func TestDraftAppendSharedBeforeSplit(t *testing.T) {
	dir, p := fixture(t)
	catalog, err := Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	entry := catalog.Entries[0]
	for _, side := range []string{"right", "left"} {
		b := entry.Block(side)
		b.Branch = side
		p.Rig.Blocks = append(p.Rig.Blocks, b)
	}
	d := Draft{Preset: p}
	if err := d.Apply("+", entry); err != nil {
		t.Fatal(err)
	}
	if _, err := Prepare(d.Preset); err != nil {
		t.Fatal(err)
	}
	blocks := d.Preset.Rig.Blocks
	if d.Index != 1 || len(blocks) != 4 || blocks[1].Branch != "" || blocks[2].ID != "right" || blocks[3].ID != "left" {
		t.Fatal("misplaced shared block", d.Index)
	}
	d.Undo(false)
	if len(d.Preset.Rig.Blocks) != 3 || d.Preset.Rig.Blocks[1].ID != "right" {
		t.Fatal("undo")
	}
	d.Undo(true)
	if err := SaveAs(dir, "split.json", d.Preset); err != nil {
		t.Fatal(err)
	}
}

func TestCatalogFieldFilter(t *testing.T) {
	c := Catalog{Entries: []Entry{
		{Kind: "ir", Path: "/nam/green-a-test-amp-clean-123.wav", Name: "Other", Bytes: 1234, Favorite: true},
		{Kind: "nam", Path: "/models/green.nam", Name: "Green", Author: "Aya", Make: "Test", Gear: "Amp Head", Tags: []string{"Clean", "春"}, Bytes: 123, Favorite: true, Recent: 1},
		{Kind: "rig", Path: "/rig/green.json", Name: "Tone:Blue", Author: "Aya Ben ", Tags: []string{"Clean"}, Bytes: 123, Favorite: true, Recent: 2},
		{Kind: "nam", Path: "/models/green2.nam", Name: "Clean", Author: "Test", Gear: "Other", Tags: []string{"Aya"}, Bytes: 512, Recent: 3},
	}}
	for _, tc := range []struct {
		query string
		want  []int
	}{
		{"kind:NAM", []int{1, 3}},
		{"kind:na", nil},
		{"name:ree", []int{1}},
		{"author:AYA", []int{1, 2}},
		{"make:test", []int{1}},
		{"gear:amp", []int{1}},
		{"bytes:123", []int{1, 2}},
		{"tag:clean", []int{1, 2}},
		{"tag:春 tag:clean green KIND:nam", []int{1}},
		{"kind:ir kind:nam", nil},
		{"tone:blue", []int{2}},
		{"green 123", []int{0, 1, 2}},
	} {
		if got := c.Filter(tc.query, false, false); !slices.Equal(got, tc.want) {
			t.Errorf("%q: got %v want %v", tc.query, got, tc.want)
		}
	}
	if got := c.Filter("path:green", true, true); !slices.Equal(got, []int{2, 1, 0}) {
		t.Fatal(got)
	}
}
