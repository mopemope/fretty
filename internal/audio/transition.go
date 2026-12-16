package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

const overlapSamples = 48000 / 50 // 20 ms

// Only the callback touches work, right and pos after publication.
type transition struct {
	id          uint64
	next        *dsp.Mono
	work, right []float32
	pos         int
	deadline    time.Duration
}

func (c *transition) mix(samples, right []float32) (bool, bool) {
	x := c.work[:len(samples)]
	y := c.right[:len(samples)]
	if ok, muted := c.next.ProcessStereoGeneration(x, y, x, c.next.Generation()); !ok || muted {
		return ok, muted
	}
	for i, a := range samples {
		c.pos = min(overlapSamples, c.pos+1)
		// Keep the old signal at unity until both paths have live history.
		if c.pos <= 0 {
			continue
		}
		t := float64(c.pos) / overlapSamples
		samples[i] = float32(float64(a)*(1-t) + float64(x[i])*t)
		right[i] = float32(float64(right[i])*(1-t) + float64(y[i])*t)
	}
	return true, false
}

func (r *route) candidate(next *dsp.Mono) *transition {
	n := len(r.scratch)
	return &transition{next: next, pos: -next.WarmupSamples(), work: make([]float32, n), right: make([]float32, n), deadline: time.Second * time.Duration(n) / 48000}
}

// evaluate never processes a live Mono or the candidate that will be played.
// Both presets must be pinned, including the running Rig's current edits.
func (r *route) evaluate(ctx context.Context, from config.Preset, next *library.Ready) (*library.Fade, error) {
	old := r.active.Load()
	if old.Muted() || old.Bypassed() || next.Mono.Bypassed() || ctx.Err() != nil || r.halted() {
		return nil, nil
	}
	if pass, err := r.withinBudget(ctx, from, next.Preset); err != nil || !pass {
		return nil, err
	}
	// Never restart with input history from a partially completed fade.
	live, err := next.Preset.Rig.Prepare()
	if err != nil || ctx.Err() != nil {
		return nil, nil
	}
	live.SetGains(next.Preset.InputDB, next.Preset.OutputDB)
	return &library.Fade{Mono: live, Start: func() library.PollFade {
		return r.startFade(ctx, old, live)
	}}, nil
}

func (r *route) startFade(ctx context.Context, old, next *dsp.Mono) library.PollFade {
	change := r.candidate(next)
	if ctx.Err() != nil || r.halted() || r.active.Load() != old || old.Muted() || r.pending.Load() != nil {
		return nil
	}
	change.id = r.serial.Add(1)
	change.next.ContinueTuner(old.Generation())
	change.next.SetMuted(false)
	r.pending.Store(change)
	return func() (bool, bool) {
		if r.completed.Load() != change.id {
			return false, false
		}
		return true, r.active.Load() == change.next
	}
}

const (
	budgetBlocks = 1000
	budgetTrials = 3
)

// At most 1% may exceed the p99 target. A single missed deadline
// disqualifies the pair even if it falls outside that percentile.
type fadeBudget struct {
	period time.Duration
	slow   int
}

func (b *fadeBudget) accept(elapsed time.Duration) bool {
	if elapsed > b.period/2 {
		b.slow++
	}
	return elapsed <= b.period && b.slow <= budgetBlocks/100
}

func (r *route) withinBudget(ctx context.Context, from, to config.Preset) (bool, error) {
	n := len(r.scratch)
	if n != 64 && n != 128 && n != 256 && n != 512 {
		return false, nil
	}
	load := func(p config.Preset) *dsp.Mono {
		if p.Rig == nil || ctx.Err() != nil {
			return nil
		}
		for _, b := range p.Rig.Blocks {
			if b.SHA256 == "" {
				return nil
			}
		}
		m, err := p.Rig.Prepare()
		if err != nil {
			return nil
		}
		m.SetGains(p.InputDB, p.OutputDB)
		return m
	}
	a := load(from)
	if a == nil {
		return false, nil
	}
	b := load(to)
	if b == nil {
		return false, nil
	}
	probe, err := newRoute(r.channels, r.channel, n, a)
	if err != nil {
		return false, nil
	}
	a.SetMuted(false)
	b.SetMuted(false)
	c := probe.candidate(b)
	probe.pending.Store(c)
	in, out := make([]byte, n*r.channels*4), make([]byte, n*8)
	for i := range n {
		x := float32(.25 * math.Sin(2*math.Pi*float64(i)/64))
		binary.NativeEndian.PutUint32(in[(i*r.channels+r.channel)*4:], math.Float32bits(x))
	}
	// Nearest-rank p99 <= half a period and no missed deadline.
	warmup := b.WarmupSamples()
	for range budgetTrials {
		c.pos = -warmup
		limit := fadeBudget{period: c.deadline}
		for i := -32 - (warmup+n-1)/n; i < budgetBlocks; i++ {
			if ctx.Err() != nil || r.halted() {
				return false, nil
			}
			c.pos = min(c.pos, 0) // after priming, measure full overlap on every block
			start := time.Now()
			ok, muted := probe.process(out, in, uint32(n))
			elapsed := time.Since(start)
			if !ok {
				return false, errors.New("切替の事前計測で DSP 異常を検出しました")
			}
			if muted || i >= 0 && !limit.accept(elapsed) {
				return false, nil
			}
		}
	}
	return true, nil
}
