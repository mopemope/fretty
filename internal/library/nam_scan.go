package library

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

// NAMCache is an immutable snapshot of one successful chooser scan. The
// zero value starts a session. Workers return a replacement for the UI to
// publish only if the chooser is still active.
type NAMCache struct {
	entries map[string]Entry
}

// ScanNAM runs a single chooser scan without retaining a session cache.
func ScanNAM(dir string) (*Catalog, error) {
	c, _, err := (NAMCache{}).Scan(context.Background(), dir)
	return c, err
}

// Scan shares the traversal limits but never inspects other assets or sidecars.
// Always read and hash the file, even if its size and modification time match.
func (cache NAMCache) Scan(ctx context.Context, dir string) (*Catalog, NAMCache, error) {
	if err := ctx.Err(); err != nil {
		return nil, cache, err
	}
	var scratch []byte
	next := NAMCache{entries: make(map[string]Entry, len(cache.entries))}
	// Bound retained metadata independently of the file and entry limits.
	remaining := 4 << 20
	inspect := func(e *Entry) error {
		data, err := dsp.ReadNAMInto(e.Path, e.Bytes, scratch)
		if err != nil {
			return err
		}
		scratch = data
		if err := ctx.Err(); err != nil {
			return err
		}
		digest := sha256.Sum256(data)
		if err := ctx.Err(); err != nil {
			return err
		}
		e.Hash = hex.EncodeToString(digest[:])
		if old, ok := cache.entries[e.Path]; ok && old.Hash == e.Hash {
			*e = old
			e.Tags = slices.Clone(old.Tags)
		} else if err := e.metadata(data); err != nil {
			return err
		}
		cost := len(e.Name) + len(e.Author) + len(e.Make) + len(e.Gear) + len(e.Model) + len(e.Source) + len(e.License) + 16*len(e.Tags)
		for _, tag := range e.Tags {
			cost += len(tag)
		}
		if cost <= remaining {
			remaining -= cost
			saved := *e
			saved.Tags = slices.Clone(e.Tags)
			next.entries[e.Path] = saved
		}
		return nil
	}
	c, err := scanAssets(ctx, []string{dir}, config.AssetDirs{}, false, inspect)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		return nil, cache, err
	}
	return c, next, nil
}
