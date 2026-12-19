package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// maxDownloads bounds the Get NAM list to the newest files.
const maxDownloads = 10

// Download is a .nam file found at the top level of the download folder.
type Download struct {
	Path string
	Mod  time.Time
}

// ScanDownloads lists the newest .nam files (at most 10) of dir, newest first.
// Only regular non-symlink files directly inside dir count. A .zip is counted
// and never opened. A missing, unreadable or symlinked dir is an error.
func ScanDownloads(ctx context.Context, dir string) (nams []Download, zips int, err error) {
	if !filepath.IsAbs(dir) || !dsp.DirectAssetPath(dir) {
		return nil, 0, errors.New("Download folder unavailable")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, 0, err
	}
	for _, e := range entries {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		if ext != ".nam" && ext != ".zip" {
			continue
		}
		info, err := e.Info()
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		if ext == ".zip" {
			zips++
			continue
		}
		nams = append(nams, Download{filepath.Join(dir, e.Name()), info.ModTime()})
	}
	slices.SortStableFunc(nams, func(a, b Download) int {
		if c := b.Mod.Compare(a.Mod); c != 0 {
			return c
		}
		return strings.Compare(a.Path, b.Path)
	})
	if len(nams) > maxDownloads {
		nams = nams[:maxDownloads]
	}
	return nams, zips, nil
}
