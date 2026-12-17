package toneplan

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func fixture(t *testing.T) (string, *library.Catalog, PlanSpec) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}}
	cr := Credit{"Tester", "https://www.tone3000.com/tones/test", "Test only"}
	src := "../nam/testdata/synthetic.nam"
	if r := Import(cfg, src, cr); r.Count != 1 {
		t.Fatal(r)
	}
	if r := Import(cfg, src, cr); r.Count != 0 {
		t.Fatal(r)
	}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r := Search(c, Query{Kind: "nam"})
	if r.Count != 1 || r.Assets[0].Credit != cr || r.Assets[0].Role != "要確認" {
		t.Fatal(r)
	}
	a := r.Assets[0].Ref
	a.Role = "amp_cab"
	return dir, c, PlanSpec{Version: 1, Amp: a}
}
func TestPlan(t *testing.T) {
	dir, c, s := fixture(t)
	b := s
	b.Bass = -2
	r := Plan(c, []PlanSpec{s, b})
	if r.Count != 2 {
		t.Fatal(r)
	}
	for _, tc := range []struct {
		edit func(*PlanSpec)
		code error
	}{
		{func(p *PlanSpec) { p.Cab = &Ref{} }, Double},
		{func(p *PlanSpec) { p.Amp.Role = "unknown" }, Unknown},
		{func(p *PlanSpec) { p.Amp.Role = "amp_head" }, Missing},
		{func(p *PlanSpec) { p.Amp.SHA = "" }, Changed},
		{func(p *PlanSpec) { p.Amp.ID = "/etc/passwd" }, Changed},
		{func(p *PlanSpec) { p.Gain = 13 }, Unsupported},
		{func(p *PlanSpec) { p.Bass = 16 }, Unsupported},
		{func(p *PlanSpec) { p.Treble = 2; p.Bass = -2 }, Invalid},
	} {
		p := s
		tc.edit(&p)
		if got := Plan(c, []PlanSpec{p}); got.Code != tc.code.Error() {
			t.Fatal(got)
		}
	}
	path := c.Entries[0].Path
	if err := os.Rename(path, filepath.Join(dir, "copy")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("copy", path); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(c, s, config.Preset{}); err != Changed {
		t.Fatal(err)
	}
}
func TestRedaction(t *testing.T) {
	e := library.Entry{Kind: "nam", Path: "/secret/file", Name: "/secret/path", Source: "https://user:secret@tone3000.com/tones/a", Author: "secret@host", Tags: []string{"metal"}}
	c := &library.Catalog{Entries: []library.Entry{e, e, e, e, e, e}}
	r := Search(c, Query{Query: "metal"})
	data, err := json.Marshal(r)
	if err != nil || strings.Contains(string(data), "secret") || r.Count != 5 {
		t.Fatal(string(data), err)
	}
	if Search(c, Query{Query: "secret"}).Count != 0 {
		t.Fatal("private field searched")
	}
	for _, raw := range []string{`{"file":"/tmp/file"}`, `{"id":"a","id":"b"}`, strings.Repeat(" ", MaxJSON) + "{}"} {
		if Decode([]byte(raw), &Ref{}) == nil {
			t.Fatal("accepted")
		}
	}
}

func TestHeadCab(t *testing.T) {
	dir, _, s := fixture(t)
	cfg := config.Config{AssetDirs: config.AssetDirs{IRDir: dir}}
	src := filepath.Join(t.TempDir(), "cab.wav")
	// One PCM16 tap at 48 kHz.
	wave := []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00data\x02\x00\x00\x00\xff\x7f")
	if err := os.WriteFile(src, wave, 0600); err != nil {
		t.Fatal(err)
	}
	cr := Credit{"Tester", "https://www.tone3000.com/tones/test", "Test only"}
	r := Import(cfg, src, cr)
	if r.Count != 1 {
		t.Fatal(r)
	}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s.Amp.Role = "amp_head"
	s.Cab = &r.Assets[0].Ref
	if _, err := Resolve(c, s, config.Preset{}); err != Unknown {
		t.Fatal(err)
	}
	s.Cab.Role = "cab"
	if _, err := Resolve(c, s, config.Preset{}); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(src, 1<<20+1); err != nil {
		t.Fatal(err)
	}
	dest := t.TempDir()
	cfg.IRDir = dest
	if Import(cfg, src, cr).Count != 0 {
		t.Fatal("oversize")
	}
	if files, err := os.ReadDir(dest); err != nil || len(files) != 0 {
		t.Fatal(files, err)
	}
}
