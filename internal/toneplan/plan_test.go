package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func fixture(t testing.TB) (string, *library.Catalog, PlanSpec) {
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
	if p, err := Resolve(c, s, config.Preset{Rig: &dsp.Rig{Drive2x: true}}); err != nil || !p.Rig.Drive2x {
		t.Fatal("lost Drive quality", err)
	}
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

// One PCM16 tap at 48 kHz.
var testCab = []byte("RIFF\x26\x00\x00\x00WAVEfmt \x10\x00\x00\x00\x01\x00\x01\x00\x80\xbb\x00\x00\x00\x77\x01\x00\x02\x00\x10\x00data\x02\x00\x00\x00\xff\x7f")

func TestHeadCab(t *testing.T) {
	dir, _, s := fixture(t)
	cfg := config.Config{AssetDirs: config.AssetDirs{IRDir: dir}}
	src := filepath.Join(t.TempDir(), "cab.wav")
	if err := os.WriteFile(src, testCab, 0600); err != nil {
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
	refined := Refine(c, Refinement{Base: &s, Field: "middle_db", Deltas: []int{2}})
	if refined.Count != 2 || refined.Plans[1].Cab == nil || *refined.Plans[1].Cab != *s.Cab {
		t.Fatal(refined)
	}
	refined.Plans[1].Cab.Role = "unknown"
	if s.Cab.Role != "cab" || refined.Plans[0].Cab.Role != "cab" {
		t.Fatal("variant mutated the original cab")
	}
	q, err := (shapeRequest{Base: &s, Goal: "warmer"}).refinement()
	if err != nil {
		t.Fatal(err)
	}
	shaped := q.variants(t.Context(), &Resolver{Catalog: c}, true, false)
	if shaped.Count != 3 || !validComparison(shaped.Plans) || shaped.Plans[2].Cab == nil || *shaped.Plans[2].Cab != *s.Cab {
		t.Fatal(shaped)
	}
	pair := compareRequest{Picks: []pick{{Base: &s}, {Base: &shaped.Plans[2]}}}
	if got := pair.compare(t.Context(), &Resolver{Catalog: c}); got.Code != "ok" || got.PlanResult == nil ||
		got.Count != 2 || *got.PlanResult.Plans[1].Cab != *s.Cab {
		t.Fatal(got)
	}
	shaped.Plans[2].Cab.SHA = ""
	if got := pair.compare(t.Context(), &Resolver{Catalog: c}); got.Code != "different_assets" || got.PlanResult != nil {
		t.Fatal(got)
	}
	if validComparison(shaped.Plans) || *shaped.Plans[0].Cab != *s.Cab || s.Cab.SHA == "" {
		t.Fatal("accepted a changed IR or shared the control's IR")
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

func TestImportValidation(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Config{AssetDirs: config.AssetDirs{ModelDir: dir}}
	cr := Credit{"Tester", "https://www.tone3000.com/tones/test", "Test only"}
	src := filepath.Join(t.TempDir(), "test.nam")
	for _, bad := range []string{
		`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":true},"weights":[3e38,3.4e38]}`,
		`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1],"metadata":{"tags":123}}`,
	} {
		if err := os.WriteFile(src, []byte(bad), 0600); err != nil {
			t.Fatal(err)
		}
		if r := Import(cfg, src, cr); r.Code != Unsupported.Error() {
			t.Fatal(r)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Fatal(entries, err)
		}
	}
}
func TestImportDrift(t *testing.T) {
	dir, c, s := fixture(t)
	path := c.Entries[0].Path
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	c, err = library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r := Search(c, Query{}); r.Code != Changed.Error() || len(r.Hints) == 0 {
		t.Fatal(r)
	}
	if r := rankedGuide(t.Context(), c, "", config.Audio{}); r.Status != Changed.Error() || r.NextAction != "check_import" || len(r.Candidates) != 0 || r.PlanResult != nil {
		t.Fatalf("changed import mistaken for an empty library: %+v", r.GuideResult)
	}
	if err := os.WriteFile(filepath.Join(dir, "other.nam"), data, 0600); err != nil {
		t.Fatal(err)
	}
	mixed, err := library.Scan(dir)
	if err != nil {
		t.Fatal(err)
	}
	if r := rankedGuide(t.Context(), mixed, "", config.Audio{}); len(r.Candidates) != 1 || r.Candidates[0].ID == s.Amp.ID || r.HasMore {
		t.Fatalf("valid match hidden by changed import: %+v", r.GuideResult)
	}
	s.Amp.SHA = c.Entries[0].Hash
	if _, err := Resolve(c, s, config.Preset{}); err != Changed {
		t.Fatal(err)
	}
}
func TestImportLinkedDirectory(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "models")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{AssetDirs: config.AssetDirs{ModelDir: filepath.Join(link, "models")}}
	cr := Credit{"Tester", "https://www.tone3000.com/tones/test", "Test only"}
	if r := Import(cfg, "../nam/testdata/synthetic.nam", cr); r.Count != 0 {
		t.Fatal(r)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestPublicFields(t *testing.T) {
	e := library.Entry{Path: "model.nam", Kind: "nam", Name: "device123", Model: "SC20", Author: "Bearer secret", License: "github_pat_secret", Tags: []string{"otherDevice"}}
	c := &library.Catalog{Entries: []library.Entry{e}}
	audio := config.Audio{InputDevice: "device123", OutputDevice: "otherDevice"}
	r := SearchLocal(c, Query{Query: "SC20"}, audio)
	if r.Count != 1 || r.Assets[0].Name != "" || r.Assets[0].Credit != (Credit{}) {
		t.Fatal(r)
	}
	if r := SearchLocal(c, Query{Query: "otherDevice"}, audio); r.Count != 0 {
		t.Fatal(r)
	}
	// A device name in another case is still an identifier.
	audio = config.Audio{InputDevice: "DEVICE123", OutputDevice: "OTHERDEVICE"}
	if r := SearchLocal(c, Query{Query: "SC20"}, audio); r.Count != 1 || r.Assets[0].Name != "" {
		t.Fatal(r)
	}
	if r := SearchLocal(c, Query{Query: "otherdevice"}, audio); r.Count != 0 {
		t.Fatal(r)
	}
}
func TestPlanLimits(t *testing.T) {
	_, c, s := fixture(t)
	if r := Plan(c, []PlanSpec{s, s, s, s}); r.Code != Invalid.Error() {
		t.Fatal(r)
	}
	s.Amp.SHA = strings.Repeat("1", 64)
	if r := Plan(c, []PlanSpec{s}); r.Code != Changed.Error() {
		t.Fatal(r)
	}
}

func TestFailureHidesUnexpectedDetails(t *testing.T) {
	for _, err := range []error{&os.PathError{Op: "open", Path: "/private_key", Err: os.ErrPermission}, fmt.Errorf("unexpected /private_key: %w", Changed)} {
		if r := Failure(err); r.Code != "internal_error" || r.Count != 0 {
			t.Fatal("unexpected error disclosed")
		}
	}
}
