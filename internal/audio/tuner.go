package audio

import (
	"math"
	"sync/atomic"
	"time"

	"github.com/mopemope/fretty/internal/tuner"
)

type pitchBlock struct {
	samples  [512]float32
	n        int
	gen, pos uint64
	invalid  bool
}

// Single callback producer and single worker consumer. Atomic indices
// transfer ownership of slots. droppedEnd signals gaps even without a slot.
type analysis struct {
	active      atomic.Bool
	changed     chan struct{}
	slots       [128]pitchBlock
	write, read atomic.Uint64
	pos         uint64        // producer advances even when full
	droppedEnd  atomic.Uint64 // first usable position after the most recent drop
	result      atomic.Pointer[tuner.Reading]

	// Worker-owned contiguous history.
	window              [tuner.Window]float32
	used                int
	gen, end, next      uint64
	lastPoll, lastInput time.Time
}

// stage reserves an unpublished slot until DSP succeeds.
func (a *analysis) stage(x []float32, gen uint64) bool {
	pos := a.pos
	a.pos += uint64(len(x))
	w := a.write.Load()
	if w-a.read.Load() >= uint64(len(a.slots)) {
		a.droppedEnd.Store(a.pos)
		return false
	}
	s := &a.slots[w%uint64(len(a.slots))]
	s.n, s.gen, s.pos, s.invalid = len(x), gen, pos, false
	for i, v := range x {
		if math.Float32bits(v)&0x7fffffff > math.Float32bits(math.MaxFloat32) {
			v = 0
			s.invalid = true
		}
		s.samples[i] = v
	}
	return true
}

func (a *analysis) latest() tuner.Reading {
	if r := a.result.Load(); r != nil {
		return *r
	}
	return tuner.Reading{}
}

func (a *analysis) reset() {
	a.used = 0
	a.next = 0
	a.result.Store(nil)
}

// Consume a bounded snapshot, then analyze only the newest full window.
func (a *analysis) update(now time.Time) {
	limit := a.write.Load()
	stalled := !a.lastPoll.IsZero() && now.Sub(a.lastPoll) >= tuner.MaxAge
	a.lastPoll = now
	if stalled {
		a.reset()
		a.read.Store(limit)
		return
	}
	if a.used > 0 && now.Sub(a.lastInput) >= tuner.MaxAge {
		a.reset()
	}
	for i := a.read.Load(); i != limit; i++ {
		s := &a.slots[i%uint64(len(a.slots))]
		if s.gen != a.gen || s.pos != a.end || s.invalid {
			a.reset()
		}
		a.gen, a.end = s.gen, s.pos+uint64(s.n)
		if !s.invalid {
			keep := min(a.used, len(a.window)-s.n)
			copy(a.window[:keep], a.window[a.used-keep:a.used])
			copy(a.window[keep:], s.samples[:s.n])
			a.used = keep + s.n
			a.lastInput = now
		}
		a.read.Store(i + 1)
	}
	// A full queue can be followed by silence or a stalled producer.
	// Don't wait for the next successful enqueue to discover that gap.
	if a.used == 0 {
		return
	}
	if a.end < a.droppedEnd.Load() {
		a.reset()
		return
	}
	if a.used == len(a.window) && a.end >= a.next {
		reading := tuner.Analyze(&a.window)
		if a.end < a.droppedEnd.Load() {
			a.reset()
			return
		}
		reading.Generation, reading.At = a.gen, now
		// Publish a bounded immutable snapshot so slower UI polls can
		// replay every decision, including undetected pitches.
		reading.Previous = new(tuner.History)
		if prev := a.result.Load(); prev != nil {
			reading.Previous[0].At, reading.Previous[0].Hz = prev.At, prev.Hz
			reading.Previous[0].Candidate = prev.Candidate
			reading.Previous[0].Level = prev.Level
			copy(reading.Previous[1:], prev.Previous[:])
		}
		a.result.Store(&reading)
		// Keep sample cadence despite variable callback and polling sizes.
		if a.next == 0 {
			a.next = a.end
		}
		a.next += ((a.end-a.next)/tuner.Hop + 1) * tuner.Hop
	}
}

// Only the control side signals mode changes. The audio callback never
// sends to a channel or touches the timer.
func (a *analysis) setActive(on bool) {
	a.active.Store(on)
	select {
	case a.changed <- struct{}{}:
	default:
	}
}

// The owner calls the returned join function after device teardown.
func (a *analysis) start() func() {
	a.changed = make(chan struct{}, 1)
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(10 * time.Millisecond)
		tick.Stop()
		defer tick.Stop()
		for {
			select {
			case <-stop:
				return
			case <-a.changed:
				if a.active.Load() {
					a.lastPoll = time.Now()
					tick.Reset(10 * time.Millisecond)
				} else {
					tick.Stop()
					a.reset()
					a.read.Store(a.write.Load())
				}
			case <-tick.C:
				a.update(time.Now())
			}
		}
	}()
	return func() { close(stop); <-done }
}
