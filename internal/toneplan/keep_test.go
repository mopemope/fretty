package toneplan

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mopemope/fretty.go/internal/assetcredit"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestKeepNAM(t *testing.T) {
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	src := filepath.Join(t.TempDir(), "head.nam")
	write := func(path string, content []byte) {
		t.Helper()
		if err := os.WriteFile(path, content, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write(src, data)
	cr := Credit{"Creator", "https://tone3000.com/tones/demo", "Personal use"}
	for _, mode := range []string{"collision", "canceled", "missing", "changed", "permissions", "race", "orphan", "no author", "bad page", "no terms"} {
		t.Run(mode, func(t *testing.T) {
			var cfg config.Config
			dir := t.TempDir()
			cfg.ModelDir = dir
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			initial := filepath.Join(dir, "head.nam")
			existing := initial
			switch mode {
			case "orphan":
				existing += ".credit"
				fallthrough
			case "collision":
				write(existing, []byte("original"))
			}
			dest, err := KeepDestination(dir, src)
			if err != nil {
				t.Fatal(err)
			}
			c := cr
			switch mode {
			case "canceled":
				cancel()
			case "race":
				write(dest, []byte("original"))
			case "changed":
				write(src, append(bytes.Clone(data), ' '))
				defer write(src, data)
			case "missing":
				if err := os.Remove(src); err != nil {
					t.Fatal(err)
				}
				defer write(src, data)
			case "permissions":
				if os.Geteuid() == 0 {
					t.Skip("requires unprivileged user")
				}
				if err := os.Chmod(dir, 0500); err != nil {
					t.Fatal(err)
				}
				defer os.Chmod(dir, 0700)
			case "no author":
				c.Author = ""
			case "bad page":
				c.Source += "?token=private"
			case "no terms":
				c.License = ""
			}
			e, err := KeepNAM(ctx, cfg, src, dest, hash, c, "")
			switch mode {
			case "collision", "orphan":
				if err != nil || e.Hash != hash || dest != filepath.Join(dir, "head-2.nam") {
					t.Fatal(e, err)
				}
				catalog, err := library.Scan(dir)
				if err != nil || len(catalog.Entries) != 1 {
					t.Fatal(err, catalog)
				}
				saved := catalog.Entries[0]
				if saved.CreditState != assetcredit.Verified || saved.Hash != hash || saved.Author != cr.Author || saved.Source != cr.Source || saved.License != cr.License {
					t.Fatal(saved)
				}
			case "race":
				if err == nil {
					t.Fatal("overwritten")
				}
			default:
				files, readErr := os.ReadDir(dir)
				if err == nil || readErr != nil || len(files) != 0 {
					t.Fatal(err, readErr, files)
				}
				if (mode == "missing" || mode == "changed") && !strings.Contains(err.Error(), "load again") {
					t.Fatal(err)
				}
				return
			}
			if got, err := os.ReadFile(existing); err != nil || string(got) != "original" {
				t.Fatal("existing file changed", err)
			}
		})
	}
	if got, err := os.ReadFile(src); err != nil || !bytes.Equal(data, got) {
		t.Fatal("source changed", err)
	}
	for _, root := range []string{"", filepath.Join(t.TempDir(), "missing")} {
		if _, err := KeepDestination(root, src); err == nil {
			t.Fatal("accepted unavailable model_dir")
		}
	}
}

func TestKeepSameDirectoryRelativeSpelling(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "test.nam"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := KeepDestination(dir, dir+"/./test.nam"); err == nil {
		t.Fatal("offered duplicate copy")
	}
}

func TestKeepNAMRole(t *testing.T) {
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	hash := fmt.Sprintf("%x", sha256.Sum256(data))
	src := filepath.Join(t.TempDir(), "head.nam")
	if err := os.WriteFile(src, data, 0600); err != nil {
		t.Fatal(err)
	}
	cr := Credit{"Creator", "https://tone3000.com/tones/demo", "Personal use"}
	for _, role := range []string{"amp_head", "pedal"} {
		t.Run(role, func(t *testing.T) {
			cfg := config.Config{ModelDir: t.TempDir()}
			dest, err := KeepDestination(cfg.ModelDir, src)
			if err != nil {
				t.Fatal(err)
			}
			_, err = KeepNAM(t.Context(), cfg, src, dest, hash, cr, role)
			if role == "pedal" {
				if err == nil {
					t.Fatal("accepted")
				}
				for _, p := range []string{dest, dest + ".credit"} {
					if _, e := os.Lstat(p); !os.IsNotExist(e) {
						t.Fatal(p, e)
					}
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if e, err := library.InspectKeptNAM(dest, hash); err != nil || e.Role != "amp_head" {
				t.Fatal(e, err)
			}
		})
	}
}
