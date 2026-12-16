package audio

import (
	"bytes"
	"math"
	"testing"
	"time"
)

func TestTunerFade(t *testing.T) {
	r, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	r.analysis = &analysis{}
	r.mono.SetGains(-20, 0)
	r.mono.SetMuted(false)
	block := func(n int, want float32) {
		t.Helper()
		out := make([]byte, n*8)
		r.data(out, bytes.Repeat(pcm(1), n), uint32(n))
		if !bytes.Equal(out[len(out)-8:], pcm(want, want)) {
			t.Fatal(want, out[len(out)-8:])
		}
	}
	block(256, .2)
	r.mono.ToggleTuner()
	block(120, .15)
	block(120, .1)
	block(256, .1)
	r.mono.ToggleTuner()
	block(120, .15)
	r.mono.ToggleTuner()
	block(120, .1)
	r.mono.ToggleTuner()
	block(240, .2)
	r.mono.SetBypass(true)
	block(240, .1)
	r.mono.ToggleTuner()
	block(1, .1)
	r.mono.ToggleTuner()
	block(1, .1)
	r.mono.SetBypass(false)
	block(120, .15)
	r.mono.SetMuted(true)
	r.mono.ToggleTuner()
	block(64, 0)
	r.mono.SetMuted(false)
	block(1, .1)
	r.mono.SetGains(0, 0)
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
	gen := r.mono.ToggleTuner()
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
	if a.used != pos+len(a.slots) {
		t.Fatal(a.used)
	}
	send(64)
	a.update(now)
	if a.used != 64 {
		t.Fatal("gap", a.used)
	}
	r.mono.ToggleTuner()
	r.mono.ToggleTuner()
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
	r.mono.ToggleTuner()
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
			r.mono.SetMuted(false)
			in, out := bytes.Repeat(pcm(.25), 256), make([]byte, 256*8)
			if mode != "off" {
				r.mono.ToggleTuner()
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
	r.mono.ToggleTuner()
	now := time.Now()
	for _, hz := range []float64{440, 110, 0} {
		for i := range 6 {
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
