package library

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanNAMSkipsOtherAssets(t *testing.T) {
	root := t.TempDir()
	for name, data := range map[string]string{"bad.toml": "[", "broken.json": "{", "ONE.NAM": "{}", "ignored.wav": ""} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	// More than the entire byte budget, within the entry count and IR size limits.
	wav := filepath.Join(root, "ignored.wav")
	if err := os.Truncate(wav, 1<<20); err != nil {
		t.Fatal(err)
	}
	for i := range MaxBytes >> 20 {
		if err := os.Link(wav, filepath.Join(root, fmt.Sprintf("%d.wav", i))); err != nil {
			t.Fatal(err)
		}
	}
	c, err := ScanNAM(root)
	if err != nil || c.Skipped != 0 || len(c.Entries) != 1 || c.Entries[0].Name != "ONE.NAM" || c.Entries[0].Hash == "" {
		t.Fatal(c, err)
	}
}

func TestNAMCacheRevalidatesContent(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "amp.nam")
	write := func(name string) {
		t.Helper()
		data := `{"metadata":{"name":"` + name + `","tags":["clean"]}}`
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("one")
	st, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	var cache NAMCache
	scan := func(name string) Entry {
		t.Helper()
		c, next, err := cache.Scan(t.Context(), dir)
		if err != nil || len(c.Entries) != 1 || c.Entries[0].Name != name || len(c.Entries[0].Tags) != 1 || c.Entries[0].Tags[0] != "clean" {
			t.Fatalf("%+v %v", c, err)
		}
		cache = next
		// Public catalogs can be edited without changing later scans.
		c.Entries[0].Tags[0] = "edited"
		return c.Entries[0]
	}
	first := scan("one")
	if scan("one").Hash != first.Hash {
		t.Fatal("unstable hash")
	}
	write("two")
	if err := os.Chtimes(path, st.ModTime(), st.ModTime()); err != nil {
		t.Fatal(err)
	}
	second := scan("two")
	if second.Hash == first.Hash {
		t.Fatal("same-size change missed")
	}
	if err := os.WriteFile(path, make([]byte, st.Size()), 0600); err != nil {
		t.Fatal(err)
	}
	c, next, err := cache.Scan(t.Context(), dir)
	if err != nil || c.Skipped != 1 || len(c.Entries) != 0 || len(next.entries) != 0 {
		t.Fatal(c, err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	c, next, err = cache.Scan(t.Context(), dir)
	if err != nil || len(c.Entries) != 0 || len(next.entries) != 0 {
		t.Fatal(c, err)
	}
}

func TestNAMCacheLimitsAndCancellation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "large.nam")
	if err := os.WriteFile(path, []byte(`{"metadata":{"name":"`+strings.Repeat("x", (4<<20)+1)+`"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	c, cache, err := (NAMCache{}).Scan(t.Context(), dir)
	if err != nil || len(c.Entries) != 1 || len(cache.entries) != 0 {
		t.Fatal("large metadata must remain visible but uncached", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	if err := os.WriteFile(filepath.Join(dir, "other.nam"), []byte("{}"), 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	c, err = scanAssets(ctx, []string{dir}, c.dirs, false, func(*Entry) error {
		calls++
		cancel()
		return nil
	})
	if !errors.Is(err, context.Canceled) || c != nil || calls != 1 {
		t.Fatal(c, err, calls)
	}
}

func TestScanSkipsUnreadableDirectory(t *testing.T) {
	dir, _ := fixture(t)
	private := filepath.Join(dir, "lost+found")
	if err := os.Mkdir(private, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(private, "hidden.nam"), []byte(model), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(private, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(private, 0700) })
	if f, err := os.Open(private); err == nil {
		f.Close()
		t.Skip("directory permissions are not enforced for this user")
	}
	c, err := Scan(dir)
	if err != nil || len(c.Entries) != 1 || c.Entries[0].Path != filepath.Join(dir, "test.nam") {
		t.Fatal(c, err)
	}
	if len(c.Exclusions) != 1 || c.Exclusions[0].Path != private || c.Exclusions[0].Reason != unreadableDirectory || c.Exclusions[0].Kind != "" {
		t.Fatal(c.Exclusions)
	}
	// The scan root itself is still required.
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(dir, 0700) })
	if _, err := Scan(dir); !errors.Is(err, os.ErrPermission) {
		t.Fatal(err)
	}
}
