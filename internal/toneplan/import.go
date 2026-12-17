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
	return clean(c.Author) != "" && clean(c.License) != "" && page.MatchString(c.Source)
}
func credit(e library.Entry) Credit {
	c := Credit{Author: clean(e.Author), License: clean(e.License)}
	if page.MatchString(e.Source) {
		c.Source = e.Source
	}
	path := e.Path + ".credit"
	if st, err := os.Lstat(path); err != nil || !st.Mode().IsRegular() || st.Size() > MaxJSON {
		return c
	}
	f, err := os.Open(path)
	if err != nil {
		return c
	}
	defer f.Close()
	var r receipt
	if data, err := io.ReadAll(io.LimitReader(f, MaxJSON+1)); err == nil && Decode(data, &r) == nil && r.SHA == e.Hash && r.valid() {
		return r.Credit
	}
	return c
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
	if !cr.valid() || dir == "" {
		return Failure(Invalid)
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
		_, err = dsp.NewNAM(data)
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
