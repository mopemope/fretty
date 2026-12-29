package practice

import (
	"context"
	"errors"
	"sync/atomic"
)

const TakeCount = 3
const takeStopped = 1 << 31

// Takes owns exactly three stereo laps. The callback only writes ahead of
// the published count. Stop and publication contend on the same word.
type Takes struct {
	settings Settings
	peaks    [TakeCount][]float32
	audio    [2][]float32
	frames   int
	state    atomic.Uint32
}

func (t *Track) PrepareTakes(ctx context.Context, s Settings) (*Plan, *Takes, error) {
	if !s.Loop || s.Step != 0 || !s.Valid(t.Len()) {
		return nil, nil, errors.New("Set A/B loop and Step 0 first")
	}
	if int64(s.B-s.A)*100 > int64(30*Rate*s.Speed) {
		return nil, nil, errors.New("Use a loop up to 30s at this speed")
	}
	plan, err := t.Prepare(ctx, s, s.A)
	if err != nil {
		return nil, nil, err
	}
	n := plan.passes[0].length
	if n <= 0 || n > 30*Rate {
		return nil, nil, errors.New("Invalid take length")
	}
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	takes := &Takes{frames: n, settings: s}
	for i := range takes.peaks {
		takes.peaks[i] = make([]float32, (n+msFrames-1)/msFrames)
	}
	for i := range takes.audio {
		takes.audio[i] = make([]float32, n*TakeCount)
	}
	plan.takes = takes
	return plan, takes, ctx.Err()
}

func (t *Takes) Count() int  { return int(t.state.Load() &^ takeStopped) }
func (t *Takes) Frames() int { return t.frames }

// Audio borrows an immutable completed lap. Limit capacity to this lap.
func (t *Takes) Audio(i int) (out [2][]float32) {
	if i >= 0 && i < t.Count() {
		end := (i + 1) * t.frames
		for c := range out {
			out[c] = t.audio[c][i*t.frames : end : end]
		}
	}
	return
}

// Listen is a one-shot track. It replaces live sound, including room and
// backing, and has its own monitor attenuation and edge fades.
func (t *Takes) Listen(i int) *Plan {
	a := t.Audio(i)
	if a[0] == nil {
		return nil
	}
	p := &Plan{track: &Track{left: a[0], right: a[1]}, passes: []pass{{length: t.frames, end: t.frames, speed: 100}}, lap: 1, listen: true, volume: gain(-18)}
	p.ready.Store(1)
	p.publish()
	return p
}

func (b Block) Taking() bool    { return b.run != nil && b.run.takes != nil }
func (b Block) Listening() bool { return b.run != nil && b.run.listen }

// Capture before the device room, rhythm and backing. A contiguous copy
// may cross a lap boundary. The next block uses the actual player cursor.
func (b Block) Capture(left, right []float32) {
	if !b.Taking() || b.paused {
		return
	}
	run := b.run
	t := run.takes
	skip := min(len(left), len(run.lead)-run.count)
	start := (run.lap-1)*t.frames + run.pos
	copy(t.audio[0][start:], left[skip:])
	copy(t.audio[1][start:], right[skip:])
}

// Commit runs only after the complete callback block cleared its fault
// and mute checks. Ended plans suppress live input until the UI mutes.
func (b Block) Commit() bool {
	if !b.Taking() && !b.Listening() {
		return true
	}
	if b.player.active.Load() != b.run {
		return false
	}
	if t := b.run.takes; t != nil {
		completed := b.run.lap - 1 + b.run.pos/t.frames
		return t.state.CompareAndSwap(uint32(t.Count()), uint32(completed))
	}
	// Do not let a meter tick detach the audition before its last block.
	b.run.publish()
	return true
}

func (run *Plan) listenBlock(left, right []float32) {
	v := &run.passes[0]
	clear(left)
	clear(right)
	for i := range min(len(left), v.length-run.pos) {
		l, r := run.sample(v, 1)
		left[i] = max(-ceiling, min(ceiling, l*run.volume))
		right[i] = max(-ceiling, min(ceiling, r*run.volume))
	}
}
