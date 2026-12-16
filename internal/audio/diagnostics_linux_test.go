//go:build cgo

package audio

import (
	"bytes"
	"errors"
	"io"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
)

func TestDiagnosticsClock(t *testing.T) {
	d := newDiagnostics(config.Config{}, false)
	r, _ := newBypassRoute(1, 0, 256)
	var now time.Duration
	var elapsed time.Duration
	d.now = func() time.Duration { v := now; now += elapsed; return v }
	cb := r.callbacks(d)
	block := func(start, duration time.Duration, n uint32) {
		now, elapsed = start, duration
		cb.Data(make([]byte, 8*n), make([]byte, 4*n), n)
	}
	block(0, 1000000, 48)
	if d.IntervalMax != 0 || d.GoOver != 0 {
		t.Fatal("initial block or equality counted")
	}
	r.mono.SetMuted(false)
	block(1000000, 20833, 1)
	r.mono.SetMuted(true)
	block(1020834, 354167, 17)
	block(2000000, 3000000, 0)
	block(8000000, 100, 1)
	if d.Count != 4 || d.Min != 1 || d.Max != 48 || d.GoMax != 1000000 || d.IntervalMax != 1000000 || d.GoOver != 1 || d.IntervalOver != 1 ||
		!slices.Equal(d.Mute, []event{{0, "mute"}, {1000000, "unmute"}, {1020834, "mute"}}) ||
		!slices.Equal(d.Events, []event{{1020834, "interval_over_budget"}, {1375001, "go_over_budget"}, {2000000, "zero_frames"}}) {
		t.Fatalf("%+v", d.summary())
	}
	out := pcm(1, 1)
	now, elapsed = 9000000, 1
	cb.Data(out, nil, 1)
	cb.Stop()
	d.afterStop()
	if !bytes.Equal(out, pcm(0, 0)) || d.Count != 4 || *d.summary().FirstError != (event{9000001, "buffer"}) {
		t.Fatal(d.summary())
	}
}

func TestDiagnosticsStopAndMuteSnapshot(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 256)
	d := newDiagnostics(config.Config{}, false)
	var calls int
	d.now = func() time.Duration {
		calls++
		if calls == 2 {
			// The control changes between processing and aggregation.
			r.mono.SetMuted(false)
		}
		return time.Duration(calls)
	}
	cb := r.callbacks(d)
	out := pcm(1, 1)
	cb.Data(out, pcm(.5), 1)
	if !bytes.Equal(out, pcm(0, 0)) || !slices.Equal(d.Mute, []event{{1, "mute"}}) {
		t.Fatal(out, d.Mute)
	}
	cb.Stop()
	cb.Data(out, pcm(.5), 1)
	d.afterStop()
	if d.fault != (event{3, "stopped"}) || d.Count != 1 || !bytes.Equal(out, pcm(0, 0)) {
		t.Fatal(d.summary(), out)
	}
}

func TestDiagnosticsCapacity(t *testing.T) {
	d := newDiagnostics(config.Config{}, true)
	for i := range 100 {
		start := time.Duration(i) * time.Millisecond
		duration := 11 * time.Microsecond
		if i == 99 {
			duration = time.Second
		}
		d.record(start, start+duration, 48, true)
	}
	if d.summary().GoP99 != 20000 || d.GoMax != time.Second {
		t.Fatal(d.summary())
	}
	d = newDiagnostics(config.Config{}, false)
	for i := range 1100 {
		start := time.Duration(i) * time.Millisecond
		d.record(start, start+time.Millisecond, 1, i%2 == 0)
	}
	if d.Count != 1100 || d.Dropped != 2199-1024 || d.MuteDropped != 1100-256 || len(d.Mute) != 256 || len(d.Events) != 1024 {
		t.Fatal(d.Count, d.Dropped, d.MuteDropped)
	}
}

func TestDiagnosticsNAM(t *testing.T) {
	d := newDiagnostics(config.Config{}, false)
	off, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	on, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	data := on.callbacks(d).Data
	a, b := make([]byte, 16), make([]byte, 16)
	for i, x := range []float32{.25, .25, .25, math.MaxFloat32, .25} {
		muted := i%2 == 0 && i < 3
		off.mono.SetMuted(muted)
		on.mono.SetMuted(muted)
		in := pcm(.125, x)
		off.data(a, in, 2)
		data(b, in, 2)
		want := make([]byte, 16)
		if i == 1 {
			want = pcm(.25, .25, .5, .5)
		}
		if !bytes.Equal(a, b) || !bytes.Equal(b, want) {
			t.Fatalf("block %d: %x %x", i, a, b)
		}
	}
	if d.Count != 3 || d.fault.Kind != "inference" {
		t.Fatal(d.summary())
	}
}

type stalledFile struct{ release chan struct{} }

func (f stalledFile) Write(b []byte) (int, error) { return 0, io.ErrShortWrite }
func (f stalledFile) Close() error                { <-f.release; return nil }

func TestDiagnosticsWrite(t *testing.T) {
	d := newDiagnostics(config.Config{}, false)
	f := stalledFile{make(chan struct{})}
	err := d.finish(f, 10*time.Millisecond)
	close(f.release)
	if err == nil || errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
	if err := d.finish(f, time.Second); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}

func TestDiagnosticsAllocs(t *testing.T) {
	r, err := newNAMRoute(2, 0, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	data := r.callbacks(newDiagnostics(config.Config{}, false)).Data
	in, out := make([]byte, 2048), make([]byte, 2048)
	muted := false
	if n := testing.AllocsPerRun(100, func() {
		r.mono.SetMuted(muted)
		muted = !muted
		data(out, in, 256)
	}); n != 0 || r.fault.Load() != 0 {
		t.Fatal(n, r.fault.Load())
	}
}

func BenchmarkDiagnostics(b *testing.B) {
	for _, mode := range []string{"bypass", "nam"} {
		for _, state := range []string{"off", "on"} {
			b.Run(mode+"/"+state, func(b *testing.B) {
				r, err := newBypassRoute(2, 0, 256)
				if mode == "nam" {
					r, err = newNAMRoute(2, 0, 256, syntheticNAM(b))
				}
				if err != nil {
					b.Fatal(err)
				}
				var d *diagnostics
				if state == "on" {
					d = newDiagnostics(config.Config{}, false)
				}
				data := r.callbacks(d).Data
				r.mono.SetMuted(false)
				in, out := bytes.Repeat(pcm(.25, -.5), 256), make([]byte, 2048)
				b.ReportAllocs()
				for b.Loop() {
					data(out, in, 256)
				}
				if r.fault.Load() != 0 || d != nil && d.Count != uint64(b.N) {
					b.Fatal("invalid measurement")
				}
			})
		}
	}
}
