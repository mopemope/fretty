package practice

import (
	"context"
	"errors"
	"math"
	"sync/atomic"

	"github.com/mopemope/fretty/internal/dsp"
)

// Only the callback mutates the playback cursor. A plan is published once.
type Plan struct {
	takes                  *Takes
	listen                 bool
	paused                 atomic.Bool
	ready                  atomic.Int32
	cancel                 context.CancelFunc
	followBPM              int
	track                  *Track
	origin                 int
	passes                 []pass
	lead                   []float32
	loop, started          bool
	index, pos, lap, count int
	start                  int
	volume                 float32
	target                 atomic.Uint32
	status                 atomic.Uint64
	limited                atomic.Bool
	meter                  mixMeter
}

func (t *Track) Prepare(ctx context.Context, s Settings, frame int) (*Plan, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if !s.Valid(t.Len()) {
		return nil, errors.New("Invalid practice settings")
	}
	a, b := 0, t.Len()
	if s.Loop {
		a, b = s.A, s.B
	}
	if frame < a || frame >= b {
		frame = a
	}
	origin := 0
	if s.Transpose != 0 {
		shifted, err := t.transpose(ctx, a, b, s.Transpose)
		if err != nil {
			return nil, err
		}
		// Use loop-local offsets internally, but report original WAV frames.
		t, origin = shifted, a
		frame -= origin
		a, b = 0, t.Len()
	}
	plan := &Plan{track: t, origin: origin, loop: s.Loop, lap: 1}
	if s.FollowDelay {
		plan.followBPM = s.BPM
	}
	if s.CountIn {
		plan.lead = dsp.PracticeLeadIn(s.BPM, s.Speed, s.Meter)
	}
	for speed := s.Speed; ; speed = min(s.Goal(), speed+s.Step) {
		plan.passes = append(plan.passes, pass{speed: speed})
		if !s.Loop || speed >= s.Goal() || s.Step == 0 {
			break
		}
	}
	// Prepare short loops up front, since a seek can leave very little
	// time before the first lap. Longer ramps start with just one pass.
	n := len(plan.passes)
	if b-a > 5*Rate {
		n = 1
	}
	for i := range n {
		v, err := t.cachedPass(ctx, a, b, plan.passes[i].speed)
		if err != nil {
			return nil, err
		}
		plan.passes[i] = v
	}
	plan.ready.Store(int32(n))
	plan.pos = min(plan.passes[0].length-1, scale(frame-a, 100, s.Speed))
	plan.start = plan.pos
	plan.volume = gain(s.Volume)
	plan.target.Store(math.Float32bits(plan.volume))
	plan.publish()
	return plan, nil
}

func gain(db int) float32 { return float32(math.Pow(10, float64(max(-60, min(0, db)))/20)) }

const fadeFrames = Rate / 500 // 2 ms

type Player struct {
	active atomic.Pointer[Plan]
	// Only the callback accesses these. Never retain a stopped track.
	lastL, lastR float32
	attenuation  int
	tail         release
}

type release struct {
	l, r float32
	left int
}

func (t *release) next() (float32, float32) {
	if t.left == 0 {
		return 0, 0
	}
	t.left--
	w := float32(t.left) / fadeFrames
	return t.l * w, t.r * w
}

// A seek can replace the plan midway through a stop ramp or between
// callbacks. Keep only its last sample, never the track or cursor.
func (p *Player) beginPlan() {
	left := fadeFrames - p.attenuation
	if left > 0 && (p.lastL != 0 || p.lastR != 0) {
		if p.tail.left > 0 {
			// Another seek during the overlap. Fold both releases into one.
			w, old := float32(left)/fadeFrames, float32(p.tail.left)/fadeFrames
			p.lastL, p.lastR = p.lastL*w+p.tail.l*old, p.lastR*w+p.tail.r*old
			left = fadeFrames
		}
		p.tail = release{p.lastL, p.lastR, left}
	}
	p.lastL, p.lastR, p.attenuation = 0, 0, 0
}

type Status struct {
	Mix                                MixStatus
	Frame, Speed, Lap                  int
	Playing, Counting, Limited, Paused bool
}

func (p *Player) Start(plan *Plan) {
	p.Stop()
	if plan != nil && int(plan.ready.Load()) < len(plan.passes) {
		ctx, cancel := context.WithCancel(context.Background())
		plan.cancel = cancel
		go plan.prepareMore(ctx)
	}
	p.active.Store(plan)
}
func (p *Player) Stop() Status {
	old := p.active.Swap(nil)
	if old != nil && old.takes != nil {
		old.takes.state.Or(takeStopped)
	}
	if old != nil && old.cancel != nil {
		old.cancel()
	}
	return old.snapshot()
}
func (p *Player) Status() Status { return p.active.Load().snapshot() }

// Pause keeps the audio-owned position, including any count-in and
// acceleration. Resuming never constructs a second playback cursor.
func (p *Player) TogglePause() bool {
	run := p.active.Load()
	if run == nil || run.takes != nil || run.listen || !run.snapshot().Playing {
		return false
	}
	run.paused.Store(!run.paused.Load())
	return true
}

func (p *Player) SetVolume(db int) {
	if run := p.active.Load(); run != nil {
		run.target.Store(math.Float32bits(gain(db)))
	}
}

// One atomic snapshot keeps the 30-bit source position, transport
// flags, 8-bit speed and lap counter consistent across loop boundaries.
func (run *Plan) publish() {
	v := &run.passes[run.index]
	frame := v.start + scale(run.pos, v.speed, 100)
	word := uint64(run.lap)<<40 | uint64(v.speed)<<32
	if run.pos < v.length {
		word |= 1 << 31
	} else {
		frame = v.end
	}
	if run.count < len(run.lead) {
		word |= 1 << 30
	}
	run.status.Store(word | uint64(frame+run.origin))
}
func (run *Plan) snapshot() Status {
	if run == nil {
		return Status{}
	}
	x := run.status.Load()
	return Status{
		Frame: int(x & 0x3fffffff), Speed: int(x >> 32 & 255), Lap: int(x >> 40),
		Playing: x&(1<<31) != 0, Counting: x&(1<<30) != 0,
		Mix: run.meter.snapshot(), Limited: run.limited.Load(), Paused: run.paused.Load(),
	}
}

func (t *Track) stereo(v *pass, i int) (float32, float32) {
	var l, r float32
	if v.speed == 100 {
		l, r = t.left[v.start+i], t.right[v.start+i]
	} else {
		k, j := i/hop, i%hop
		at := v.offsets[k] + j
		l, r = t.left[at], t.right[at]
		if k > 0 && j < overlap {
			prev := v.offsets[k-1] + hop + j
			f := float32(j) / overlap
			l = t.left[prev] + f*(l-t.left[prev])
			r = t.right[prev] + f*(r-t.right[prev])
		}
	}
	return l, r
}

func (run *Plan) sample(v *pass, ready int) (float32, float32) {
	t, i := run.track, run.pos
	if run.count < len(run.lead) {
		x := run.lead[run.count]
		run.count++
		return x, x
	}
	l, r := t.stereo(v, i)
	// Taper both loop edges and the first samples after a seek.
	f := float32(min(fadeFrames, i-run.start, v.length-1-i)) / fadeFrames
	run.pos++
	if run.pos == v.length && run.loop && (run.takes == nil || run.lap < TakeCount) {
		run.pos, run.start = 0, 0
		run.lap++
		run.index = min(run.index+1, ready-1)
	}
	return l * f, r * f
}

// Silence discards a pending release immediately on mute or interruption.
// Like Mix, it must be called only by the audio consumer.
func (p *Player) Silence() {
	p.tail = release{}
	p.lastL, p.lastR, p.attenuation = 0, 0, 0
}

// Mix receives the final stereo guitar path only when audible. The
// backing cannot create a full-scale peak or hide existing clipping.
func (p *Player) Mix(left, right []float32) {
	p.Block().Mix(left, right)
}

func (b Block) Mix(left, right []float32) {
	p, run := b.player, b.run
	if p == nil {
		return
	}
	if b.Listening() {
		p.Silence()
		run.listenBlock(left, right)
		return
	}
	if run == nil || b.paused {
		// Ramp the last backing sample to zero without advancing the
		// cursor, count-in or guitar. A quick resume reverses this ramp.
		if run == nil && p.lastL == 0 && p.lastR == 0 && p.tail.left == 0 {
			p.attenuation = 0
			return
		}
		for i := 0; i < len(left) && (p.attenuation < fadeFrames || p.tail.left > 0); i++ {
			tl, tr := p.tail.next()
			p.attenuation = min(fadeFrames, p.attenuation+1)
			w := float32(fadeFrames-p.attenuation) / fadeFrames
			left[i], right[i], _ = run.addStereo(left[i], right[i], p.lastL*w+tl, p.lastR*w+tr)
		}
		if run == nil && p.attenuation == fadeFrames {
			p.Silence()
		}
		return
	}
	if !run.started {
		p.beginPlan()
		run.started = true
	}
	target := math.Float32frombits(run.target.Load())
	for i := range left {
		v := &run.passes[run.index]
		tl, tr := p.tail.next()
		if run.pos >= v.length {
			if run.takes != nil {
				clear(left[i:])
				clear(right[i:])
				p.Silence()
				break
			}
			// A seek to the final few frames can end before the old fade.
			if p.tail.left == 0 {
				break
			}
			left[i], right[i], _ = run.addStereo(left[i], right[i], tl, tr)
			continue
		}
		counting := run.count < len(run.lead)
		l, r := run.sample(v, b.ready)
		if counting && p.tail.left > 0 {
			// The count-in has no seek taper of its own.
			f := float32(fadeFrames-p.tail.left) / fadeFrames
			l, r = l*f, r*f
		}
		run.volume += max(-1.0/240, min(1.0/240, target-run.volume))
		p.lastL, p.lastR = l*run.volume, r*run.volume
		p.attenuation = max(0, p.attenuation-1)
		w := float32(fadeFrames-p.attenuation) / fadeFrames
		x, y, limited := run.addStereo(left[i], right[i], p.lastL*w+tl, p.lastR*w+tr)
		run.meter.observe(left[i]+tl, right[i]+tr, l*w, r*w, limited)
		left[i], right[i] = x, y
	}
	if run.pos >= run.passes[run.index].length {
		run.meter.publish()
	}
	run.publish()
}

func (run *Plan) addStereo(l, r, a, b float32) (float32, float32, bool) {
	x, left := addTrack(l, a)
	y, right := addTrack(r, b)
	if run != nil && (left || right) {
		run.limited.Store(true)
	}
	return x, y, left || right
}

func addTrack(x, y float32) (float32, bool) {
	if x > ceiling || x < -ceiling {
		return x, false
	}
	z := max(-ceiling, min(ceiling, x+y))
	return z, z != x+y
}
