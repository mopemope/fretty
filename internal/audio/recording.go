package audio

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/mopemope/fretty/internal/recording"
)

const slots = 128

// A take has at most 28,800,000 nonempty blocks. Pack the frame and
// block counts with the gate so Stop and publish have ONE ordering.
const (
	blockStep uint64 = 1 << 25
	preparing uint64 = 1 << 60
	producing uint64 = 1 << 61
	overflow  uint64 = 1 << 62
	stopped   uint64 = 1 << 63
)

func framesOf(s uint64) int { return int(s & (blockStep - 1)) }

func blocksOf(s uint64) uint32 { return uint32(s / blockStep) }

type take struct {
	state    atomic.Uint64
	read     atomic.Uint32
	deadline atomic.Pointer[time.Time]
	// nil until either timeout (empty) or publication (absolute path) wins.
	publication   atomic.Pointer[string]
	diPublication atomic.Pointer[string]
	finished      time.Time // Read only after done.
	done          chan struct{}
	result        recording.Status
}

type sink interface {
	WriteBlock([]byte) error
	Finish(error, func(string) error, func() error) (string, error)
}

type recorder struct {
	diInput  []byte
	openPair func(...string) (sink, sink, error)
	openDI   func(...string) (sink, error)
	ring     [slots][]byte
	lengths  [slots]int
	current  atomic.Pointer[take] // Control and worker lifetime, including preparation.
	armed    atomic.Pointer[take] // Only generations ready at callback entry.
	fault    atomic.Bool
	// Control only. Never held across I/O or a worker join.
	mu         sync.Mutex
	closed     bool
	generation uint64
	open       func(...string) (sink, error)
}

func newRecorder(maxBlock int, exclude ...string) *recorder {
	r := &recorder{open: func(extra ...string) (sink, error) {
		return recording.New(slices.Concat(exclude, extra)...)
	}}
	r.openDI = func(extra ...string) (sink, error) { return recording.NewDI(slices.Concat(exclude, extra)...) }
	r.openPair = func(extra ...string) (sink, sink, error) { return recording.NewPair(slices.Concat(exclude, extra)...) }
	r.diInput = make([]byte, maxBlock*4)
	data := make([]byte, slots*maxBlock*12)
	for i := range r.ring {
		n := maxBlock * 12
		r.ring[i] = data[:n:n]
		data = data[n:]
	}
	return r
}

// begin pins this exact generation before processing. A stale pointer
// cannot acquire a stopped take, even after its ring has been reused.
func (r *recorder) begin() *take {
	t := r.armed.Load()
	if t != nil {
		s := t.state.Load()
		if s&(preparing|stopped|producing) == 0 && t.state.CompareAndSwap(s, s|producing) {
			return t
		}
	}
	return nil
}

func (r *recorder) publish(t *take, out []byte) {
	s := t.state.Load()
	if s&stopped == 0 && len(out) > 0 {
		pos := blocksOf(s)
		next := s &^ producing
		if pos-t.read.Load() == slots {
			next |= stopped | overflow
		} else {
			stride, limit := 8, recording.MaxFrames
			if t.result.DI {
				stride, limit = 4, recording.MaxDIFrames
			} else if t.result.Pair {
				limit = recording.MaxDIFrames
			}
			n := min(len(out)/stride, limit-framesOf(s))
			r.lengths[pos%slots] = n * stride
			copy(r.ring[pos%slots][:n*stride], out)
			// Both streams share a ring cursor and one publication CAS.
			if t.result.Pair {
				copy(r.ring[pos%slots][n*8:n*12], r.diInput[:n*4])
			}
			next += blockStep + uint64(n)
			if framesOf(next) == limit {
				next |= stopped
			}
		}
		if t.state.CompareAndSwap(s, next) {
			return
		}
	}
	// Stop won. Acknowledge the producer without advancing either cursor.
	t.state.And(^producing)
}

func (r *recorder) Stop() {
	if t := r.current.Load(); t != nil {
		t.state.Or(stopped)
	}
}

func (r *recorder) fail() {
	r.fault.Store(true)
	r.Stop()
}

func (r *recorder) shutdown() {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.closed = true
	r.Stop()
	r.mu.Unlock()
}

func (r *recorder) Start(extraDirs ...string)   { r.start(false, false, extraDirs...) }
func (r *recorder) StartDI(extraDirs ...string) { r.start(true, false, extraDirs...) }

func (r *recorder) StartPair(extraDirs ...string) { r.start(false, true, extraDirs...) }

func (r *recorder) start(di, pair bool, extraDirs ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.closed || r.fault.Load() || r.Status().Busy() {
		return
	}
	r.generation++
	t := &take{done: make(chan struct{})}
	t.result.Generation = r.generation
	t.result.DI, t.result.Pair = di, pair
	t.state.Store(preparing)
	r.current.Store(t)
	if r.fault.Load() {
		r.Stop()
	}
	go r.run(t, slices.Clone(extraDirs))
}

func (r *recorder) Status() recording.Status {
	t := r.current.Load()
	if t == nil {
		return recording.Status{}
	}
	select {
	case <-t.done:
		return t.result
	default:
	}
	ready := r.armed.Load() == t
	s := t.state.Load()
	return recording.Status{
		DI: t.result.DI, Pair: t.result.Pair, Generation: t.result.Generation, Frames: framesOf(s),
		Preparing: s&stopped == 0 && !ready,
		Active:    s&stopped == 0 && ready,
		Saving:    s&stopped != 0,
	}
}

func (r *recorder) run(t *take, extraDirs []string) {
	defer func() { t.finished = time.Now(); close(t.done) }()
	var w, di sink
	var err error
	switch {
	case t.result.Pair:
		w, di, err = r.openPair(extraDirs...)
	case t.result.DI:
		w, err = r.openDI(extraDirs...)
	default:
		w, err = r.open(extraDirs...)
	}
	if err != nil {
		t.state.Or(stopped)
		t.result.Err = err
		return
	}
	if t.state.CompareAndSwap(preparing, 0) {
		r.armed.Store(t)
		// Retire before closing done, so a new generation cannot be cleared.
		defer r.armed.Store(nil)
	}
	check := func() error {
		if r.fault.Load() {
			return errors.New("Audio path failed")
		}
		if deadline := t.deadline.Load(); deadline != nil && !time.Now().Before(*deadline) {
			return errors.New("Save timed out")
		}
		return nil
	}
	for {
		s := t.state.Load()
		if s&overflow != 0 {
			err = errors.New("Recording buffer full")
		}
		if err == nil {
			err = check()
		}
		if err != nil {
			t.state.Or(stopped)
			if t.state.Load()&producing == 0 {
				break
			}
		} else if pos := t.read.Load(); pos != blocksOf(s) {
			i := pos % slots
			n := r.lengths[i]
			err = w.WriteBlock(r.ring[i][:n])
			if err == nil && di != nil {
				err = di.WriteBlock(r.ring[i][n : n+n/2])
			}
			if err == nil {
				t.read.Store(pos + 1)
			} else {
				t.state.Or(stopped)
			}
			continue
		} else if s&(stopped|producing) == stopped {
			break
		}
		time.Sleep(time.Millisecond)
	}
	t.result.Frames = framesOf(t.state.Load())
	finish := func(dst sink, pub *atomic.Pointer[string]) (string, error) {
		return dst.Finish(err, func(path string) error {
			if e := check(); e != nil {
				return e
			}
			if !pub.CompareAndSwap(nil, &path) {
				return errors.New("Save timed out")
			}
			return nil
		}, check)
	}
	t.result.Path, t.result.Err = finish(w, &t.publication)
	if di != nil {
		var diErr error
		t.result.DIPath, diErr = finish(di, &t.diPublication)
		switch {
		case diErr != nil && t.result.Err != nil:
			t.result.Err = fmt.Errorf("Mix and DI failed: %w", errors.Join(t.result.Err, diErr))
		case diErr != nil:
			t.result.Err = fmt.Errorf("Mix saved, DI failed: %w", diErr)
		case t.result.Err != nil:
			t.result.Err = fmt.Errorf("DI saved, Mix failed: %w", t.result.Err)
		}
	}
}

// Called after terminal restoration and device teardown. The worker owns
// only Go storage and its file, even when a filesystem call outlives us.
func (r *recorder) report(out io.Writer, timeout time.Duration) {
	if r == nil {
		return
	}
	t := r.current.Load()
	if t == nil {
		return
	}
	// The worker checks the deadline itself even when the timer goroutine
	// is scheduled late or Link is already in progress.
	limit := time.Now().Add(timeout)
	t.deadline.CompareAndSwap(nil, &limit)
	deadline := *t.deadline.Load()
	select {
	case <-t.done:
		if !t.finished.Before(deadline) {
			break
		}
		s := t.result
		reason := ""
		if (s.DI || s.Pair) && s.Frames == recording.MaxDIFrames {
			reason = "30 s DI limit "
		} else if s.Frames == recording.MaxFrames {
			reason = "10 min limit "
		}
		if s.Path != "" {
			fmt.Fprintf(out, "%sRecording saved %q\n", reason, s.Path)
		}
		if s.DIPath != "" {
			fmt.Fprintf(out, "%sDI saved %q\n", reason, s.DIPath)
		}
		if s.Err != nil {
			fmt.Fprintf(out, "%sRecording error %q\n", reason, s.Err.Error())
		}
		return
	case <-time.After(time.Until(deadline)):
	}
	// Never wait for filesystem cleanup. Before the commit decision the inode
	// is anonymous, and after it the complete WAV may already be visible.
	var canceled string
	t.publication.CompareAndSwap(nil, &canceled)
	if t.result.Pair {
		t.diPublication.CompareAndSwap(nil, &canceled)
		if path := *t.diPublication.Load(); path != "" {
			fmt.Fprintf(out, "DI timed out during publication. Check %q\n", path)
		} else {
			fmt.Fprintln(out, "DI timed out. Publication canceled")
		}
	}
	if path := *t.publication.Load(); path != "" {
		fmt.Fprintf(out, "Recording timed out during publication. Check %q\n", path)
	} else {
		fmt.Fprintln(out, "Recording timed out. Publication canceled")
	}
}

func (r *route) rejectRecording(t *take) {
	if r.recording != nil {
		if r.fault.Load() != 0 {
			r.recording.fail()
		}
		if t != nil {
			t.state.And(^producing)
		}
	}
}
