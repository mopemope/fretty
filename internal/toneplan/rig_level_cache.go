package toneplan

import (
	"context"
	"crypto/sha256"
	"encoding/json/v2"
	"sync"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

// Only retain hashes and raw meter readings. All I/O and inference run
// outside this lock on preparation workers, never on the audio thread.
var levels struct {
	sync.Mutex
	next    int
	entries [64]struct {
		key   [32]byte
		raw   measuredLevel
		valid bool
	}
}

func (source levelSource) measure(ctx context.Context, p config.Preset, device *float64, factor int) (measuredLevel, error) {
	if err := ctx.Err(); err != nil {
		return measuredLevel{}, err
	}
	// Offline comparisons use a request-specific phrase and tempo. Never
	// associate those readings with the default live probe.
	if source.previewBPM != 0 {
		return source.renderLevel(ctx, p, device, factor)
	}
	// Recheck assets even on hits. Bind the probe to exactly these hashes
	// so a replacement during preparation cannot poison the cache.
	p = library.Clone(p)
	for i := range p.Rig.Blocks {
		_, hash, err := p.Rig.ReadBlockAsset(i)
		if err != nil {
			return measuredLevel{}, err
		}
		p.Rig.Blocks[i].SHA256 = hash
	}
	// Fine trim and OUTPUT are applied after measurement on every recall.
	p.Rig.FineTrimDB = 0
	b, err := json.Marshal(struct {
		Rig           *dsp.Rig
		Scale, Device *float64
		Input, Factor int
		DI            [32]byte
	}{p.Rig, p.Rig.FullScale, device, p.InputDB, factor, source.digest})
	if err != nil {
		return measuredLevel{}, err
	}
	key := sha256.Sum256(b)
	levels.Lock()
	for _, entry := range levels.entries {
		if entry.valid && entry.key == key {
			levels.Unlock()
			return entry.raw, ctx.Err()
		}
	}
	levels.Unlock()
	raw, err := source.renderLevel(ctx, p, device, factor)
	if err != nil {
		return measuredLevel{}, err
	}
	levels.Lock()
	entry := &levels.entries[levels.next]
	entry.key, entry.raw, entry.valid = key, raw, true
	levels.next = (levels.next + 1) % len(levels.entries)
	levels.Unlock()
	return raw, nil
}
