package toneplan

import (
	"encoding/json/v2"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

type receipt struct {
	Credit
	SHA string `json:"sha256"`
}

func (c Credit) valid() bool {
	return clean(c.Author) != "" && clean(c.License) != "" && publicPage(c.Source)
}
func publicPage(s string) bool { return page.MatchString(s) && !sensitive.MatchString(s) }

func credit(e library.Entry) (Credit, error) {
	c := Credit{Author: clean(e.Author), License: clean(e.License)}
	if publicPage(e.Source) {
		c.Source = e.Source
	}
	path := e.Path + ".credit"
	st, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return c, nil
	}
	if err != nil || !st.Mode().IsRegular() || st.Size() > MaxJSON {
		return Credit{}, Changed
	}
	f, err := os.Open(path)
	if err != nil {
		return Credit{}, Changed
	}
	defer f.Close()
	var r receipt
	data, err := io.ReadAll(io.LimitReader(f, MaxJSON+1))
	if err != nil || Decode(data, &r) != nil || r.SHA != e.Hash || !r.valid() {
		return Credit{}, Changed
	}
	return r.Credit, nil
}

func directPath(path string) bool {
	resolved, err := filepath.EvalSymlinks(path)
	return err == nil && resolved == filepath.Clean(path)
}

var importFailed = errors.New("import_failed")

// Import is a human-only operation. Publish the asset last, with no replacement.
func Import(cfg config.Config, path string, cr Credit) Result {
	dir, kind := cfg.ModelDir, "nam"
	switch strings.ToLower(filepath.Ext(path)) {
	case ".wav":
		dir, kind = cfg.IRDir, "ir"
	case ".nam":
	default:
		return Failure(Invalid)
	}
	if !cr.valid() || dir == "" || mentionsDevice(cr.Author, cfg.Audio) || mentionsDevice(cr.Source, cfg.Audio) || mentionsDevice(cr.License, cfg.Audio) {
		return Failure(Invalid)
	}
	if !directPath(dir) || !directPath(path) {
		return Failure(importFailed)
	}
	if st, err := os.Lstat(dir); err != nil || !st.IsDir() {
		return Failure(importFailed)
	}
	if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() {
		return Failure(importFailed)
	}
	b := dsp.Block{File: path, Kind: kind}
	data, hash, err := b.ReadAsset()
	if err != nil {
		return Failure(importFailed)
	}
	if kind == "nam" {
		if err = library.CheckMetadata(data); err == nil {
			err = dsp.CheckNAMBytes(data)
		}
	} else {
		err = b.ValidateIR(data)
	}
	if err != nil {
		return Failure(Unsupported)
	}
	dest := filepath.Join(dir, filepath.Base(path))
	if _, err := os.Lstat(dest); !errors.Is(err, os.ErrNotExist) {
		return Failure(importFailed)
	}
	meta, err := json.Marshal(receipt{cr, hash})
	if err != nil {
		return Failure(importFailed)
	}
	if publish(dest+".credit", meta) != nil {
		return Failure(importFailed)
	}
	if publish(dest, data) != nil {
		os.Remove(dest + ".credit")
		return Failure(importFailed)
	}
	return Result{Version: 1, Count: 1, Code: "ok", Assets: []Asset{{Ref: Ref{id(library.Entry{Path: dest}), hash, "要確認"}, Credit: cr, Kind: kind}}}
}
func publish(dest string, data []byte) error {
	f, err := os.CreateTemp(filepath.Dir(dest), ".tone-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return os.Link(f.Name(), dest)
}
