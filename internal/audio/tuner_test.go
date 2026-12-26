package audio

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/mopemope/fretty/internal/tuner"
)

func TestTunerFade(t *testing.T) {
	r, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	r.analysis = &analysis{}
	r.active.Load().SetGains(-20, 0)
	r.active.Load().SetMuted(false)
	block := func(n int, want float32) {
		t.Helper()
		out := make([]byte, n*8)
		r.data(out, bytes.Repeat(pcm(1), n), uint32(n))
		if !bytes.Equal(out[len(out)-8:], pcm(want, want)) {
			t.Fatal(want, out[len(out)-8:])
		}
	}
	block(256, .2)
	r.active.Load().ToggleTuner()
	block(120, .15)
	block(120, .1)
	block(256, .1)
	r.active.Load().ToggleTuner()
	block(120, .15)
	r.active.Load().ToggleTuner()
	block(120, .1)
	r.active.Load().ToggleTuner()
	block(240, .2)
	r.active.Load().SetBypass(true)
	block(240, .1)
	r.active.Load().ToggleTuner()
	block(1, .1)
	r.active.Load().ToggleTuner()
	block(1, .1)
	r.active.Load().SetBypass(false)
	block(120, .15)
	r.active.Load().SetMuted(true)
	r.active.Load().ToggleTuner()
	block(64, 0)
	r.active.Load().SetMuted(false)
	block(1, .1)
	r.active.Load().SetGains(0, 0)
	w := r.analysis.write.Load()
	for _, v := range []float32{math.MaxFloat32, 1} {
		out := pcm(1, 1)
		r.data(out, pcm(v), 1)
		if !bytes.Equal(out, pcm(0, 0)) || r.fault.Load() != faultInference || r.analysis.write.Load() != w {
			t.Fatal("fault")
		}
	}
}

func TestTunerQueue(t *testing.T) {
	r, err := newBypassRoute(2, 1, 512)
	if err != nil {
		t.Fatal(err)
	}
	a := &analysis{}
	r.analysis = a
	gen := r.active.Load().ToggleTuner()
	now := time.Now()
	send := func(n int) { r.data(make([]byte, n*8), bytes.Repeat(pcm(1, .25), n), uint32(n)) }
	send(0)
	pos := 0
	for i, n := range []int{64, 128, 256, 512, 17} {
		send(n)
		s := &a.slots[i]
		if s.n != n || s.pos != uint64(pos) || s.gen != gen || s.samples[n-1] != .25 {
			t.Fatal(i)
		}
		pos += n
	}
	a.update(now)
	if a.used != pos {
		t.Fatal(a.used)
	}
	for range len(a.slots) + 1 {
		send(1)
	}
	a.update(now)
	if a.used != 0 {
		t.Fatal(a.used)
	}
	send(64)
	a.update(now)
	if a.used != 64 {
		t.Fatal("gap", a.used)
	}
	r.active.Load().ToggleTuner()
	r.active.Load().ToggleTuner()
	send(17)
	a.update(now)
	if a.used != 17 {
		t.Fatal("generation")
	}
	r.data(make([]byte, 8), pcm(1, float32(math.NaN())), 1)
	a.update(now)
	if a.used != 0 {
		t.Fatal("NaN")
	}
	send(64)
	a.update(now)
	send(64)
	a.update(now.Add(time.Second))
	if a.used != 0 {
		t.Fatal("stall")
	}
	r.stopped.Store(true)
	send(64)
	if a.write.Load() != a.read.Load() {
		t.Fatal("stopped")
	}
}

func TestTunerAllocations(t *testing.T) {
	r, err := newBypassRoute(1, 0, 512)
	if err != nil {
		t.Fatal(err)
	}
	a := &analysis{}
	r.analysis = a
	in, out := make([]byte, 2048), make([]byte, 4096)
	run := func() {
		if n := testing.AllocsPerRun(100, func() { r.data(out, in, 512) }); n != 0 {
			t.Fatal(n)
		}
	}
	run()
	if a.write.Load() != 0 {
		t.Fatal("off")
	}
	r.active.Load().ToggleTuner()
	run()
	if a.write.Load() != 101 {
		t.Fatal("enqueue")
	}
	for range len(a.slots) {
		r.data(out, in, 512)
	}
	run()
	if a.write.Load() != uint64(len(a.slots)) {
		t.Fatal("full")
	}
}

func BenchmarkRouteTuner(b *testing.B) {
	for _, mode := range []string{"off", "enqueue", "full"} {
		b.Run(mode, func(b *testing.B) {
			r, err := newBypassRoute(1, 0, 256)
			if err != nil {
				b.Fatal(err)
			}
			a := &analysis{}
			r.analysis = a
			r.active.Load().SetMuted(false)
			in, out := bytes.Repeat(pcm(.25), 256), make([]byte, 256*8)
			if mode != "off" {
				r.active.Load().ToggleTuner()
			}
			if mode == "full" {
				for range len(a.slots) {
					r.data(out, in, 256)
				}
			}
			for b.Loop() {
				r.data(out, in, 256)
				if mode == "enqueue" {
					a.read.Store(a.write.Load())
				}
			}
		})
	}
}

func TestTunerLatestWindow(t *testing.T) {
	r, err := newBypassRoute(1, 0, 512)
	if err != nil {
		t.Fatal(err)
	}
	a := &analysis{}
	r.analysis = a
	r.active.Load().ToggleTuner()
	now := time.Now()
	for _, hz := range []float64{440, 110, 0} {
		for i := range (tuner.Window + 511) / 512 {
			var x [512]float32
			for j := range x {
				x[j] = float32(math.Sin(2 * math.Pi * hz * float64(i*512+j) / 48000))
			}
			r.data(make([]byte, 512*8), pcm(x[:]...), 512)
		}
		if hz == 440 {
			continue
		} // worker fell behind by an entire window
		now = now.Add(100 * time.Millisecond)
		a.update(now)
		if math.Abs(a.latest().Hz-hz) > .01 || !a.latest().At.Equal(now) {
			t.Fatal(a.latest())
		}
	}
	for i := 1; i <= 3; i++ {
		a.update(now.Add(time.Duration(i) * 100 * time.Millisecond))
	}
	if a.used != 0 || !a.latest().At.IsZero() {
		t.Fatal("input stalled")
	}
}

func TestTunerClosing(t *testing.T) {
	r, err := newBypassRoute(1, 0, 64)
	if err != nil {
		t.Fatal(err)
	}
	r.analysis = &analysis{}
	r.active.Load().ToggleTuner()
	r.active.Load().SetMuted(false)
	// close has begun, but the mute store hasn't reached the callback yet.
	r.closing.Store(true)
	out := pcm(1, 1)
	ok, muted := r.process(out, pcm(.25), 1)
	if ok || !muted || !bytes.Equal(out, pcm(0, 0)) || r.analysis.write.Load() != 0 || r.fault.Load() != 0 {
		t.Fatalf("closing: ok=%t muted=%t out=%x", ok, muted, out)
	}
}

func TestTunerOverflowWithoutNextBlock(t *testing.T) {
	r, err := newBypassRoute(1, 0, 64)
	if err != nil {
		t.Fatal(err)
	}
	a := &analysis{}
	r.analysis = a
	r.active.Load().ToggleTuner()
	r.active.Load().SetMuted(false)
	pos := 0
	send := func() {
		var x [64]float32
		for i := range x {
			x[i] = float32(math.Sin(2 * math.Pi * 110 * float64(pos) / 48000))
			pos++
		}
		out := make([]byte, 512)
		r.data(out, pcm(x[:]...), 64)
		if !bytes.Equal(out[:8], pcm(x[0], x[0])) {
			t.Fatal("dropped audio")
		}
	}
	now := time.Now()
	for range len(a.slots) + 1 {
		send()
	}
	a.update(now)
	if a.used != 0 || a.latest().Hz != 0 {
		t.Fatalf("pre-gap data presented as fresh: %+v", a.latest())
	}
	for range (tuner.Window + 63) / 64 {
		send()
	}
	a.update(now.Add(70 * time.Millisecond))
	if a.latest().Note != "A2" {
		t.Fatal("did not recover", a.latest())
	}
}

func TestTunerNAMHistory(t *testing.T) {
	// One-sample delay makes the last input during full dry audible in the
	// first sample of the return fade. Muting must feed the delay a zero.
	const delay = `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":2,"bias":false},"weights":[0,1]}`
	for _, muted := range []bool{false, true} {
		r, err := newNAMRoute(1, 0, 256, []byte(delay))
		if err != nil {
			t.Fatal(err)
		}
		r.analysis = &analysis{}
		r.active.Load().ToggleTuner()
		r.active.Load().SetMuted(false)
		r.data(make([]byte, 256*8), make([]byte, 256*4), 256)
		out := pcm(0, 0)
		r.data(out, pcm(.25), 1)
		r.active.Load().SetMuted(muted)
		r.data(out, pcm(.5), 1)
		want := float32(.5)
		if muted {
			want = 0
		}
		if !bytes.Equal(out, pcm(want, want)) {
			t.Fatal("dry", out)
		}
		r.active.Load().ToggleTuner()
		r.active.Load().SetMuted(false)
		r.data(out, pcm(0), 1)
		want *= 1 - float32(239)/240
		if !bytes.Equal(out, pcm(want, want)) || r.fault.Load() != 0 {
			t.Fatal("history", muted, out)
		}
	}
}

func TestTunerInputLevel(t *testing.T) {
	r, err := newBypassRoute(1, 0, 512)
	if err != nil {
		t.Fatal(err)
	}
	a := &analysis{}
	r.analysis = a
	gen := r.active.Load().ToggleTuner()
	now := time.Unix(100, 0)
	for _, tc := range []struct {
		hz, amplitude, dc float64
		level             tuner.InputLevel
		pitched           bool
	}{
		{0, 0, 0, tuner.Silent, false},
		{110, .001, .125, tuner.Weak, false}, // DC offset must not hide a low AC level.
		{50, .125, 0, tuner.Present, false},  // below the detector's pitch range
		{110, .125, 0, tuner.Present, true},
	} {
		for i := range (tuner.Window + 511) / 512 {
			var x [512]float32
			for j := range x {
				x[j] = float32(tc.dc + tc.amplitude*math.Sin(2*math.Pi*tc.hz*float64(512*i+j)/48000))
			}
			out := make([]byte, 512*8)
			r.data(out, pcm(x[:]...), 512)
			if !bytes.Equal(out, make([]byte, len(out))) {
				t.Fatal("audible while muted")
			}
		}
		now = now.Add(75 * time.Millisecond)
		a.update(now)
		got := a.latest()
		if got.Level != tc.level || got.Generation != gen || (got.Hz > 0) != tc.pitched {
			t.Fatal(tc, got)
		}
	}
}

func TestTunerPublishedHistory(t *testing.T) {
	a := new(analysis)
	now := time.Unix(100, 0)
	feed := func(gen uint64, hz float64) tuner.Reading {
		for i := range (tuner.Window + 511) / 512 {
			var x [512]float32
			for j := range x {
				phase := 2 * math.Pi * hz * float64(i*512+j) / 48000
				x[j] = float32(.05*math.Sin(phase) + .5*math.Sin(3*phase))
			}
			if !a.stage(x[:], gen) {
				t.Fatal("queue full")
			}
			a.write.Add(1)
		}
		now = now.Add(75 * time.Millisecond)
		a.update(now)
		return a.latest()
	}
	first := feed(1, 110)
	gap := feed(1, 0)
	last := feed(1, 110)
	h := last.Previous
	if first.Hz == 0 || first.Previous == nil || !first.Previous[0].At.IsZero() {
		t.Fatalf("initial snapshot changed: %+v", first)
	}
	if h == nil || h[0].Level != gap.Level || h[1].Level != first.Level || h[0].At != gap.At || h[0].Hz != 0 || h[1].At != first.At || h[1].Hz != first.Hz {
		t.Fatalf("history: %+v", h)
	}
	if !(math.Abs(first.Candidate-110) < .01) || h[1].Candidate != first.Candidate || h[0].Candidate != 0 {
		t.Fatalf("lost or stale harmonic candidate: %+v", h)
	}
	if next := feed(2, 110); next.Previous == nil || !next.Previous[0].At.IsZero() {
		t.Fatal("history crossed generations")
	}
}
