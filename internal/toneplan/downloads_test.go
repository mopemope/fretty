package toneplan

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
)

func downloadFixture(t *testing.T) (string, []byte) {
	t.Helper()
	for _, key := range []string{"XDG_DOWNLOAD_DIR", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_CONFIG_DIRS"} {
		t.Setenv(key, t.TempDir())
	}
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	return os.Getenv("XDG_DOWNLOAD_DIR"), data
}

func TestDiscoverAndDownloads(t *testing.T) {
	dir, data := downloadFixture(t)
	call := func(op, input string) Result {
		t.Helper()
		r := Execute(t.Context(), op, []byte(input))
		b, err := json.Marshal(r)
		if err != nil || strings.Contains(string(b), dir) || strings.Contains(string(b), "secret") {
			t.Fatal(string(b), err)
		}
		return r
	}
	r := call("discover", `{"query":"クリーン warm"}`)
	if r.Link != "https://www.tone3000.com/search?format=nam&gear=amp-cab&q=clean+warm" || r.NextAction != "open_link" {
		t.Fatal(r)
	}
	for _, op := range []string{"discover", "downloads"} {
		for _, input := range []string{`{"query":"/secret"}`, `{"path":"secret"}`, `{"url":"secret"}`, `{"query":null}`} {
			if r := call(op, input); r.Code != "invalid_request" {
				t.Fatal(r)
			}
		}
		ctx, cancel := context.WithCancel(t.Context())
		cancel()
		if Execute(ctx, op, []byte("{}")).Code != "cancelled" {
			t.Fatal(op)
		}
	}
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("schema_version = 1\n[audio]\ninput_device = 'secret'\noutput_device = 'speaker'\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if r := call("discover", `{"query":"secret clean"}`); strings.Contains(r.Link, "&q=") {
		t.Fatal(r)
	}
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("secret.zip", data)
	if r := call("downloads", "{}"); r.Status != "no_downloads" || len(r.Hints) == 0 {
		t.Fatal(r)
	}
	write("bad.nam", []byte("{"))
	write("rate.nam", []byte(strings.Replace(string(data), "48000", "44100", 1)))
	write("receipt.nam", data)
	write("receipt.nam.credit", []byte("{}"))
	if r := call("downloads", "{}"); r.Status != "no_compatible_downloads" || len(r.Downloads) != 3 {
		t.Fatal(r)
	}
	write("secret.NAM", data)
	if err := os.Symlink(filepath.Join(dir, "secret.NAM"), filepath.Join(dir, "alias.nam")); err != nil {
		t.Fatal(err)
	}
	r = call("downloads", "{}")
	if r.Count != 1 || len(r.Downloads) != 4 || r.NextAction != "select_download" {
		t.Fatal(r)
	}
	for _, d := range r.Downloads {
		switch d.Name {
		case "":
			if d.Status != "compatible" || d.Amp == nil || d.Amp.Role != "要確認" {
				t.Fatal(d)
			}
		case "receipt.nam":
			if d.Status != "check_import" || d.Amp != nil {
				t.Fatal(d)
			}
		default:
			if d.Status != "incompatible" || d.Amp != nil {
				t.Fatal(d)
			}
		}
	}
	if LatestBatchID() != "" {
		t.Fatal("unexpected staging")
	}
	linked := filepath.Join(t.TempDir(), "linked")
	if err := os.Symlink(dir, linked); err != nil {
		t.Fatal(err)
	}
	t.Setenv("XDG_DOWNLOAD_DIR", linked)
	if r := call("downloads", "{}"); r.Code != "downloads_unavailable" {
		t.Fatal(r)
	}
}

func TestDownloadPreparation(t *testing.T) {
	dir, data := downloadFixture(t)
	if _, err := config.Init(); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "capture.nam")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	call := func(op string, q any) Result {
		t.Helper()
		b, err := json.Marshal(q)
		if err != nil {
			t.Fatal(err)
		}
		return Execute(t.Context(), op, b)
	}
	r := call("downloads", struct{}{})
	if r.Count != 1 {
		t.Fatal(r)
	}
	a := *r.Downloads[0].Amp
	q := map[string]any{"amp": &a}
	if x := call("prepare", q); x.NextAction != "confirm_role" {
		t.Fatal(x)
	}
	a.Role = "amp_head"
	if x := call("prepare", q); x.NextAction != "select_cab" {
		t.Fatal(x)
	}
	a.Role = "amp_cab"
	q["query"] = "capture"
	if x := call("prepare", q); x.Code != "invalid_request" {
		t.Fatal(x)
	}
	delete(q, "query")
	if x := call("guide", q); x.PlanResult == nil || len(x.PlanResult.Plans) != 3 {
		t.Fatal(x)
	}
	x := call("prepare", q)
	if x.Code != "ok" || len(x.Measurements) != 3 || x.Batch != "" || LatestBatchID() != "" {
		t.Fatal(x)
	}
	x.Stage()
	if x.Batch == "" || x.Measurements[0].Slot != 1 {
		t.Fatal(x)
	}
	refined := call("refine", Refinement{Batch: &x.Batch, Slot: new(1), Field: "middle_db", Deltas: []int{-1}})
	if refined.Count != 2 || refined.Plans[1].Amp != a {
		t.Fatal(refined)
	}
	if y := call("evaluate", refined); y.Code != "ok" || len(y.Measurements) != 2 {
		t.Fatal(y)
	}
	if err := os.WriteFile(file, append(data, ' '), 0600); err != nil {
		t.Fatal(err)
	}
	if y := call("prepare", q); y.Status != Changed.Error() || len(y.Measurements) > 0 {
		t.Fatal(y)
	}
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(file, past, past); err != nil {
		t.Fatal(err)
	}
	for i := range 10 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.nam", i)), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if y := call("prepare", q); y.NextAction != "reselect" {
		t.Fatal(y)
	}
	if y := call("downloads", struct{}{}); y.Count != 10 {
		t.Fatal(y)
	}
}

func TestDownloadHeadWithLibraryIR(t *testing.T) {
	dir, data := downloadFixture(t)
	ir := t.TempDir()
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append([]byte("ir_dir = '"+ir+"'\n"), cfg...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ir, "cab.wav"), testCab, 0600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "Head.nam")
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	amp := Execute(t.Context(), "downloads", []byte("{}")).Downloads[0].Amp
	amp.Role = "amp_head"
	cab := Execute(t.Context(), "search", []byte(`{"kind":"ir"}`)).Assets[0].Ref
	cab.Role = "cab"
	req, err := json.Marshal(guideRequest{Amp: amp, Cab: &cab})
	if err != nil {
		t.Fatal(err)
	}
	r := Execute(t.Context(), "prepare", req)
	if r.Code != "ok" || len(r.Plans) != 3 || r.Plans[0].Cab == nil || *r.Plans[0].Cab != cab || r.Plans[0].Amp != *amp {
		t.Fatal(r)
	}
	if err := os.Rename(file, file+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file+".old", file); err != nil {
		t.Fatal(err)
	}
	if r := Execute(t.Context(), "prepare", req); r.NextAction != "reselect" || len(r.Measurements) > 0 {
		t.Fatal(r)
	}
}
