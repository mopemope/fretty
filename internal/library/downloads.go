package library

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// maxDownloads bounds the Get NAM list to the newest files.
const (
	maxDownloads       = 10
	downloadBatch      = 128
	maxDownloadEntries = 16384
)

// ErrDownloadEntries reports a folder larger than the listing budget.
var ErrDownloadEntries = errors.New("Too many entries in the download folder; select a smaller folder")

// Download is a .nam file found at the top level of the download folder.
type Download struct {
	Path string
	Mod  time.Time
}

// ScanDownloads lists the newest .nam files (at most 10) of dir, newest first.
// Only regular non-symlink files directly inside dir count. A .zip is counted
// and never opened. A missing, unreadable or symlinked dir is an error.
func ScanDownloads(ctx context.Context, dir string) ([]Download, int, error) {
	return scanDownloads(ctx, dir, maxDownloadEntries)
}

func scanDownloads(ctx context.Context, dir string, limit int) ([]Download, int, error) {
	if err := ctx.Err(); err != nil {
		return nil, 0, err
	}
	if !filepath.IsAbs(dir) || !dsp.DirectAssetPath(dir) {
		return nil, 0, errors.New("Download folder unavailable")
	}
	f, err := openScanDir(dir)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	if !dsp.DirectAssetPath(dir) {
		return nil, 0, errors.New("Download folder unavailable")
	}
	return collectDownloads(ctx, dir, f.ReadDir, limit)
}

func collectDownloads(ctx context.Context, dir string, readDir func(int) ([]os.DirEntry, error), limit int) ([]Download, int, error) {
	var nams []Download
	seen, zips := 0, 0
	for {
		if err := ctx.Err(); err != nil {
			return nil, 0, err
		}
		entries, err := readDir(min(downloadBatch, limit-seen+1))
		seen += len(entries)
		if seen > limit {
			return nil, 0, ErrDownloadEntries
		}
		if err != nil && err != io.EOF {
			return nil, 0, err
		}
		for _, e := range entries {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			ext := strings.ToLower(filepath.Ext(e.Name()))
			if (ext != ".nam" && ext != ".zip") || !e.Type().IsRegular() {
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
			d := Download{filepath.Join(dir, e.Name()), info.ModTime()}
			i, _ := slices.BinarySearchFunc(nams, d, compareDownloads)
			if i < maxDownloads {
				nams = slices.Insert(nams, i, d)
				if len(nams) > maxDownloads {
					nams[maxDownloads] = Download{}
					nams = nams[:maxDownloads]
				}
			}
		}
		if err == io.EOF {
			if err := ctx.Err(); err != nil {
				return nil, 0, err
			}
			return nams, zips, nil
		}
	}
}

func compareDownloads(a, b Download) int {
	if c := b.Mod.Compare(a.Mod); c != 0 {
		return c
	}
	return strings.Compare(a.Path, b.Path)
}
