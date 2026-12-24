package library

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestScanDownloads(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "dl")
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0700); err != nil {
		t.Fatal(err)
	}
	base := time.Now().Add(-time.Hour)
	write := func(path string, age int) {
		t.Helper()
		if err := os.WriteFile(path, []byte("{}"), 0600); err != nil {
			t.Fatal(err)
		}
		mod := base.Add(time.Duration(age) * time.Minute)
		if err := os.Chtimes(path, mod, mod); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 12; i++ {
		name := fmt.Sprintf("m%02d.nam", i)
		if i == 11 {
			name = "m11.NAM"
		}
		write(filepath.Join(dir, name), i)
	}
	write(filepath.Join(dir, "sub", "inner.nam"), 30)
	write(filepath.Join(dir, "a.zip"), 31)
	write(filepath.Join(dir, "notes.txt"), 32)
	write(filepath.Join(root, "outside.nam"), 33)
	if err := os.Symlink(filepath.Join(root, "outside.nam"), filepath.Join(dir, "link.nam")); err != nil {
		t.Fatal(err)
	}
	nams, zips, err := ScanDownloads(t.Context(), dir)
	if err != nil || zips != 1 || len(nams) != 10 {
		t.Fatalf("got %d nams, %d zips, %v", len(nams), zips, err)
	}
	if got := filepath.Base(nams[0].Path); got != "m11.NAM" {
		t.Fatalf("newest first: %s", got)
	}
	if got := filepath.Base(nams[9].Path); got != "m02.nam" {
		t.Fatalf("oldest kept: %s", got)
	}
	for _, d := range nams {
		if filepath.Base(d.Path) == "link.nam" || filepath.Base(d.Path) == "inner.nam" {
			t.Fatal(d.Path)
		}
	}

	linked := filepath.Join(root, "linked")
	if err := os.Symlink(dir, linked); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{linked, filepath.Join(root, "missing"), filepath.Join(dir, "notes.txt"), "relative"} {
		if _, _, err := ScanDownloads(t.Context(), bad); err == nil {
			t.Fatal("no error for", bad)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := ScanDownloads(ctx, dir); err == nil {
		t.Fatal("canceled scan succeeded")
	}
}

func TestScanDownloadsEntryBudget(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"z.nam", "a.nam", "archive.zip", "ignored.txt"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, nil, 0600); err != nil {
			t.Fatal(err)
		}
		now := time.Unix(1800000000, 0)
		if err := os.Chtimes(path, now, now); err != nil {
			t.Fatal(err)
		}
	}
	nams, zips, err := scanDownloads(t.Context(), dir, 4)
	if err != nil || zips != 1 || len(nams) != 2 || filepath.Base(nams[0].Path) != "a.nam" {
		t.Fatalf("exact limit and equal timestamp: %v %d %v", nams, zips, err)
	}
	nams, zips, err = scanDownloads(t.Context(), dir, 3)
	if err == nil || nams != nil || zips != 0 {
		t.Fatalf("over limit must report no partial results: %v %d %v", nams, zips, err)
	}
}
