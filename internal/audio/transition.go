package audio

import (
	"context"
	"encoding/binary"
	"errors"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

const overlapSamples = 48000 / 50 // 20 ms

// Only the callback touches work, right and pos after publication.
type transition struct {
	trace       *switchTrace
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
	next.ApplyAutoNAM(r.autoNAMDBu)
	next.InheritDelayTempo(&r.active.Load().Controls)
	n := len(r.scratch)
	return &transition{next: next, pos: -next.SwitchWarmupSamples(), work: make([]float32, n), right: make([]float32, n), deadline: time.Second * time.Duration(n) / 48000}
}

// evaluate never processes a live Mono or the candidate that will be played.
// Both presets must be pinned, including the running Rig's current edits.
func (r *route) evaluate(ctx context.Context, from config.Preset, next *library.Ready) (*library.Fade, error) {
	trace := traceFrom(ctx)
	old := r.active.Load()
	if mismatch := transitionMismatch(old.OversampleDelay(), old.OversampleFactor(), next.Mono.OversampleDelay(), next.Mono.OversampleFactor()); mismatch != "" {
		trace.decision(mismatch)
		return nil, nil
	}
	if old.Bypassed() || next.Mono.Bypassed() {
		trace.decision("bypass")
		return nil, nil
	}
	if old.Muted() || ctx.Err() != nil || r.halted() {
		trace.decision("inactive")
		return nil, nil
	}
	builder := new(dsp.RigBuilder)
	result, err := r.withinBudget(ctx, from, next.Preset, next.Mono.DelayTempoOr(old.DelayTempo()), builder)
	if err != nil || result != admitted {
		switch {
		case err != nil:
			trace.decision("probe_error")
		case result == overBudget:
			trace.decision("over_budget")
		default:
			trace.decision("unassessed")
		}
		return nil, err
	}
	// Never restart with input history from a partially completed fade.
	live, err := prepareAtDelay(builder, next.Preset.Rig, old.OversampleDelay(), old.OversampleFactor())
	if err != nil || ctx.Err() != nil {
		trace.decision("unassessed")
		return nil, nil
	}
	trace.decision("admitted")
	live.SetQualityRequest(next.Mono.QualityRequest())
	if db, ok := next.Mono.RigTrimDB(); ok {
		live.SetRigTrimDB(db)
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
	change.trace = traceFrom(ctx)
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
	// Repeated near-deadline blocks leave little time for the audio server.
	guard2x              bool
	previousNearDeadline bool
}

func (b *fadeBudget) accept(elapsed time.Duration) bool {
	if b.guard2x {
		near := elapsed > b.period*4/5
		if near && b.previousNearDeadline {
			return false
		}
		b.previousNearDeadline = near
	}
	if elapsed > b.period/2 {
		b.slow++
	}
	return elapsed <= b.period && b.slow <= budgetBlocks/100
}

func (r *route) withinBudget(ctx context.Context, from, to config.Preset, nextBPM int, builder *dsp.RigBuilder) (admission, error) {
	n := len(r.scratch)
	active := r.active.Load()
	if !config.ValidBlockFrames(n) {
		return unassessed, nil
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
		m, err := prepareAtDelay(builder, p.Rig, active.OversampleDelay(), active.OversampleFactor())
		if err != nil {
			return nil
		}
		m.SetGains(p.InputDB, p.OutputDB)
		return m
	}
	a := load(from)
	if a == nil {
		return unassessed, nil
	}
	b := load(to)
	if b == nil {
		return unassessed, nil
	}
	probe, err := newRoute(r.channels, r.channel, n, a)
	if err != nil {
		return unassessed, nil
	}
	if r.room != nil {
		probe.room = timedRoom(r.room.mix, r.room.decayMS, len(r.room.pre)/48)
	}
	probe.configureAutoNAM(r.autoNAMDBu)
	setProbeTempos(active, a, b, nextBPM)
	pass, err := probe.measureBudget(ctx, b, r.halted)
	if err != nil || ctx.Err() != nil || r.halted() {
		return unassessed, err
	}
	if !pass {
		return overBudget, nil
	}
	return admitted, nil
}

// A keeps the current rhythm. B needs the destination's actual synced
// delay taps even if Quick Switch shortens the live handoff.
func setProbeTempos(active, a, b *dsp.Mono, nextBPM int) {
	a.ProbeRhythm(&active.Controls)
	b.SetDelayTempo(nextBPM)
}

// Measure an isolated route. A nil second processor measures steady playback.
func (probe *route) measureBudget(ctx context.Context, b *dsp.Mono, halted func() bool) (bool, error) {
	if b != nil && b.OversampleFactor() == 2 && probe.active.Load().OversampleFactor() == 2 {
		return measureDoubleFade(ctx, func() (bool, error) {
			return probe.runBudget(ctx, b, halted, runtime.Gosched)
		})
	}
	return probe.runBudget(ctx, b, halted, nil)
}

// A repeating 750 Hz tone can bypass the independent peak tracker.
// For Tone Down on either side, use a six-string strum on the last
// trial. Each half second includes a release and a 50 ms rest so the
// probe measures repeated attacks, acquisition and sustained tracking.
var budgetStrum = sync.OnceValue(func() []uint32 {
	const length = 48000 / 2
	signal := make([]uint32, length)
	for i := range length - 2400 {
		var v float64
		for stringIndex, hz := range [...]float64{98, 123.5, 147, 196, 247, 392} {
			at := i - stringIndex*480
			if at < 0 {
				break
			}
			for harmonic := 1; harmonic <= 6; harmonic++ {
				v += .03 / float64(harmonic) * math.Sin(2*math.Pi*hz*float64(harmonic*at)/48000)
			}
		}
		v *= min(1, float64(length-2400-i)/480)
		signal[i] = math.Float32bits(float32(v))
	}
	return signal
})

func probeToneDown(m *dsp.Mono) bool {
	if m == nil {
		return false
	}
	p := m.Settings().Pitch
	return p.Mix > 0 && (p.Semitones == -1 || p.Semitones == -2)
}

func (probe *route) fillStrum(in []byte, signal []uint32, pos int) int {
	for i := probe.channel * 4; i < len(in); i += probe.channels * 4 {
		binary.NativeEndian.PutUint32(in[i:], signal[pos])
		pos++
		if pos == len(signal) {
			pos = 0
		}
	}
	return pos
}

func (probe *route) runBudget(ctx context.Context, b *dsp.Mono, halted func() bool, yield func()) (bool, error) {
	n := len(probe.scratch)
	a := probe.active.Load()
	a.SetMuted(false)
	warmup := a.WarmupSamples()
	var c *transition
	if b != nil {
		b.SetMuted(false)
		c = probe.candidate(b)
		// Always exercise the delayed taps before measuring admission.
		warmup = max(warmup, b.WarmupSamples())
		probe.pending.Store(c)
	}
	in, out := make([]byte, n*probe.channels*4), make([]byte, n*8)
	for i := range n {
		x := float32(.25 * math.Sin(2*math.Pi*float64(i)/64))
		binary.NativeEndian.PutUint32(in[(i*probe.channels+probe.channel)*4:], math.Float32bits(x))
	}
	// Nearest-rank p99 <= half a period and no missed deadline.
	period := time.Second * time.Duration(n) / 48000
	yieldEvery := (overlapSamples + n - 1) / n
	for trial := range budgetTrials {
		var strum []uint32
		if trial == budgetTrials-1 && (probeToneDown(a) || probeToneDown(b)) {
			strum = budgetStrum()
		}
		pos := 0
		if c != nil {
			c.pos = -warmup
		}
		limit := fadeBudget{period: period, guard2x: a.OversampleDelay() > 0}
		for i := -32 - (warmup+n-1)/n; i < budgetBlocks; i++ {
			// Yield between callbacks once per fade's worth of audio
			// so a long probe can share a Go processor with playback.
			if yield != nil && i%yieldEvery == 0 {
				yield()
			}
			if ctx.Err() != nil || halted() {
				return false, nil
			}
			if strum != nil {
				pos = probe.fillStrum(in, strum, pos)
			}
			// After priming, measure full overlap on every block.
			if c != nil {
				c.pos = min(c.pos, 0)
			}
			start := time.Now()
			ok, muted := probe.process(out, in, uint32(n))
			elapsed := time.Since(start)
			if !ok {
				return false, errors.New("DSP failure during playback preflight. Check the Rig")
			}
			if muted || i >= 0 && !limit.accept(elapsed) {
				return false, nil
			}
		}
	}
	return true, nil
}
