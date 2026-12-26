package practice

import (
	"context"
	"sync"

	"github.com/mopemope/fretty/internal/dsp"
)

// The decoded track owns the cache. Even at 50% a ten-minute pass has at
// most 60,000 offsets. Twelve slots fit the longest ramp and stay under 6 MiB.
const cacheSlots = 12

type passCache struct {
	mu      sync.Mutex
	entries []pass
}

// Preparation workers only. No playback state is cached. A published pass
// keeps its own reference to the immutable offsets after eviction.
func (t *Track) cachedPass(ctx context.Context, a, b, speed int) (pass, error) {
	if err := ctx.Err(); err != nil {
		return pass{}, err
	}
	if speed == 100 {
		return t.schedule(ctx, a, b, speed)
	}
	c := &t.cache
	c.mu.Lock()
	defer c.mu.Unlock()
	for i, v := range c.entries {
		if v.start == a && v.end == b && v.speed == speed {
			copy(c.entries[1:i+1], c.entries[:i])
			c.entries[0] = v
			return v, ctx.Err()
		}
	}
	v, err := t.schedule(ctx, a, b, speed)
	if err != nil {
		return pass{}, err
	}
	if len(c.entries) < cacheSlots {
		c.entries = append(c.entries, pass{})
	}
	copy(c.entries[1:], c.entries)
	c.entries[0] = v
	return v, nil
}

// This worker can publish more offsets, never a playback cursor. Stopping
// retires the entire plan even if publication races with cancellation.
func (run *Plan) prepareMore(ctx context.Context) {
	base := run.passes[0]
	for i := int(run.ready.Load()); i < len(run.passes); i++ {
		v, err := run.track.cachedPass(ctx, base.start, base.end, run.passes[i].speed)
		if err != nil || ctx.Err() != nil {
			return
		}
		run.passes[i] = v
		run.ready.Store(int32(i + 1))
	}
}

// Block pins the same cursor and available passes for the guitar delay
// and backing mix. A late worker cannot change speed halfway through a block.
type Block struct {
	player *Player
	paused bool
	run    *Plan
	ready  int
}

func (p *Player) Block() Block {
	run := p.active.Load()
	b := Block{player: p, run: run}
	if run != nil {
		b.paused = run.paused.Load()
		b.ready = int(run.ready.Load())
	}
	return b
}

func (b Block) Tempo() dsp.PracticeTempo {
	run := b.run
	if run == nil || b.paused || run.followBPM == 0 {
		return dsp.PracticeTempo{}
	}
	v := &run.passes[run.index]
	if run.pos >= v.length {
		return dsp.PracticeTempo{}
	}
	t := dsp.PracticeTempo{BPM100: run.followBPM * v.speed, ChangeAt: len(run.lead) - run.count + v.length - run.pos}
	if run.loop {
		t.Next100 = run.followBPM * run.passes[min(run.index+1, b.ready-1)].speed
	}
	return t
}
