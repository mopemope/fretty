package toneplan

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
)

func mixedFolder(t testing.TB) string {
	t.Helper()
	root := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", root)
	t.Setenv("XDG_CONFIG_DIRS", root)
	path, err := config.Init()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(path, append([]byte("model_dir = '"+dir+"'\n"), data...), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "a.nam"), []byte(`{"metadata":{"name":"Clean"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func BenchmarkSearchNAM(b *testing.B) {
	dir := mixedFolder(b)
	// The library hashes WAV bytes without decoding them during search.
	data := make([]byte, 128<<10)
	for i := range 32 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.wav", i)), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
	q := []byte(`{"kind":"nam"}`)
	b.ReportAllocs()
	for b.Loop() {
		if r := Execute(b.Context(), "search", q); r.Count != 1 {
			b.Fatal(r)
		}
	}
}

func TestToneScanScope(t *testing.T) {
	dir := mixedFolder(t)
	write := func(name string, data []byte) {
		if err := os.WriteFile(filepath.Join(dir, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("b.wav", testCab)
	write("broken.rig", []byte("{"))
	for _, kind := range []string{"nam", "ir", ""} {
		_, c, err := catalog(t.Context(), kind)
		if err != nil {
			t.Fatal(err)
		}
		want := 1
		if kind == "" {
			want = 2
		}
		if len(c.Entries) != want || c.Skipped != 0 || kind != "" && c.Entries[0].Kind != kind {
			t.Fatal(kind, c)
		}
	}
	q := []byte(`{"kind":"nam"}`)
	before := Execute(t.Context(), "search", q)
	write("a.nam", []byte(`{"metadata":{"name":"Dirty"}}`))
	after := Execute(t.Context(), "search", q)
	if before.Count != 1 || after.Count != 1 || before.Assets[0].SHA == after.Assets[0].SHA || after.Assets[0].Name != "Dirty" {
		t.Fatal(before, after)
	}
}

func TestToneScanBudget(t *testing.T) {
	dir := mixedFolder(t)
	// Excluded files still count. Sparse files need no model data.
	for i := range 32 {
		path := filepath.Join(dir, fmt.Sprintf("%d.nam", i))
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Truncate(path, 16<<20); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := catalog(t.Context(), "ir"); err != libraryError {
		t.Fatal(err)
	}
}
