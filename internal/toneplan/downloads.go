package toneplan

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/mopemope/fretty.go/internal/assetcredit"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

// Keep the source in the opaque reference through refinement and handoff.
// Neither the host nor the proposal supplies a path or a list position.
const downloadPrefix = "download:"

type Download struct {
	Name   string `json:"name,omitempty"`
	Status string `json:"status"`
	Amp    *Ref   `json:"amp,omitempty"`
}

func discovery(ctx context.Context, op string, data []byte) Result {
	var q struct {
		Query string `json:"query"`
	}
	if op == "discover" {
		if Decode(data, &q) != nil || clean(q.Query) != q.Query {
			return Failure(Invalid)
		}
	} else if Decode(data, &struct{}{}) != nil {
		return Failure(Invalid)
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	cfg, err := config.LoadResolved("")
	if err != nil && !errors.Is(err, config.ErrNoConfig) {
		return Failure(ConfigError)
	}
	if op == "discover" {
		r := guidance("find_online", "open_link", "Open the TONE3000 search, check the terms and download a single Amp + Cab NAM yourself. Then request tone_downloads.")
		r.Link = toneLink(q.Query, cfg.Audio)
		return r
	}
	files, zips, err := recentDownloads(ctx)
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	if errors.Is(err, library.ErrDownloadEntries) {
		return guideError(errors.New("downloads_unavailable"), "check_folder", "Downloads has too many entries. Move the intended .nam into your configured NAM folder.")
	}
	if err != nil {
		return guideError(errors.New("downloads_unavailable"), "check_folder", "Check the local Downloads folder and its permissions.")
	}
	r := guidance("no_downloads", "download_nam", "Download a .nam file manually, then run tone_downloads again.")
	if zips > 0 {
		r.Hints = []string{"Extract ZIP archives yourself and put the .nam directly in Downloads."}
	}
	for _, file := range files {
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		d := inspectDownload(file.Path, cfg.Audio)
		r.Downloads = append(r.Downloads, d)
		if d.Amp != nil {
			r.Count++
		}
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	if r.Count > 0 {
		r.Status, r.NextAction, r.Message = "downloads", "select_download", "Confirm the file and cabinet role with the user. Pass its amp with the confirmed role to tone_prepare only with staging approval. A Head also needs a confirmed local cab IR."
	} else if len(files) > 0 {
		r.Status, r.NextAction, r.Message = "no_compatible_downloads", "check_files", "Check the downloaded files, compatibility and any import receipts."
	}
	return r
}

func recentDownloads(ctx context.Context) ([]library.Download, int, error) {
	dir, err := config.DownloadDir()
	if err != nil {
		return nil, 0, err
	}
	return library.ScanDownloads(ctx, dir)
}

func inspectDownload(path string, audio config.Audio) Download {
	d := Download{Name: safeField(filepath.Base(path), audio), Status: "unreadable"}
	if !dsp.DirectAssetPath(path) {
		return d
	}
	data, hash, err := (dsp.Block{Kind: "nam", File: path}).ReadAsset()
	if err != nil {
		return d
	}
	if library.CheckMetadata(data) != nil || dsp.CheckNAMBytes(data) != nil {
		d.Status = "incompatible"
		return d
	}
	if _, state := assetcredit.ReadReceipt(path, hash); state == assetcredit.Invalid {
		d.Status = "check_import"
		return d
	}
	d.Status = "compatible"
	d.Amp = &Ref{ID: downloadID(path), SHA: hash, Role: "要確認"}
	return d
}

func downloadID(path string) string { return downloadPrefix + id(library.Entry{Path: path}) }

func (r Ref) downloaded() bool { return strings.HasPrefix(r.ID, downloadPrefix) }

// Re-enumerate the same bounded set. A replacement, a link or an older
// file displaced from the list requires a fresh selection.
func downloadedEntry(ctx context.Context, ref Ref) (library.Entry, error) {
	var empty library.Entry
	key := strings.TrimPrefix(ref.ID, downloadPrefix)
	if !digestPattern.MatchString(key) || !digestPattern.MatchString(ref.SHA) {
		return empty, Invalid
	}
	files, _, err := recentDownloads(ctx)
	if err != nil {
		return empty, Changed
	}
	for _, file := range files {
		if downloadID(file.Path) != ref.ID {
			continue
		}
		if !dsp.DirectAssetPath(file.Path) {
			break
		}
		e, err := library.InspectNAM(file.Path)
		if err != nil || e.Hash != ref.SHA {
			break
		}
		return e, nil
	}
	return empty, Changed
}
