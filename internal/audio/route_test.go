package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"slices"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func newBypassRoute(channels, channel, frames int) (*route, error) {
	return newRoute(channels, channel, frames, &dsp.Mono{})
}

func pcm(samples ...float32) []byte {
	buf := new(bytes.Buffer)
	if err := binary.Write(buf, binary.NativeEndian, samples); err != nil {
		panic(err)
	}
	return buf.Bytes()
}

func TestRoute(t *testing.T) {
	for _, tc := range []struct {
		channels, channel int
		input, stereo     []byte
	}{
		{1, 0, pcm(.25, -.5, 1), pcm(.25, .25, -.5, -.5, 1, 1)},
		{2, 0, pcm(.25, 1, -.5, 1, 0, 1), pcm(.25, .25, -.5, -.5, 0, 0)},
		{3, 1, pcm(-1, .75, 1, -1, -.25, 1, -1, .125, 1), pcm(.75, .75, -.25, -.25, .125, .125)},
		{2, 1, pcm(1, float32(math.NaN()), 1, float32(math.Inf(-1)), 1, float32(math.Inf(1))), pcm(0, 0, 0, 0, 0, 0)},
	} {
		r, err := newBypassRoute(tc.channels, tc.channel, 256)
		if err != nil {
			t.Fatal(err)
		}
		original := slices.Clone(tc.input)
		out := make([]byte, 25)
		for i, muted := range []bool{true, false, true, false} {
			if i > 0 {
				r.active.Load().SetMuted(muted)
			}
			for j := range out {
				out[j] = 0xff
			}
			r.data(out[:24], tc.input, 3)
			want := tc.stereo
			if muted {
				want = make([]byte, 24)
			}
			if r.fault.Load() != 0 || out[24] != 0xff || !bytes.Equal(out[:24], want) || !bytes.Equal(original, tc.input) {
				t.Fatalf("%d ch, index %d, step %d: %x", tc.channels, tc.channel, i, out)
			}
		}
	}
}

func TestInvalidRoute(t *testing.T) {
	for _, ch := range []int{-1, 2, 100} {
		if _, err := newBypassRoute(2, ch, 256); err == nil {
			t.Fatalf("accepted channel %d", ch)
		}
	}
	for _, tc := range []struct {
		in, out int
		frames  uint32
	}{{0, 8, 1}, {7, 8, 1}, {8, 7, 1}, {8, 9, 1}, {16, 16, 2}, {0, 8, ^uint32(0)}} {
		r, _ := newBypassRoute(2, 1, 1)
		r.active.Load().SetMuted(false)
		out := bytes.Repeat([]byte{255}, tc.out)
		r.data(out, make([]byte, tc.in), tc.frames)
		if r.fault.Load() != faultBuffer || !bytes.Equal(out, make([]byte, tc.out)) {
			t.Fatal(tc)
		}
		out = pcm(1, 1)
		r.data(out, pcm(1, 1), 1)
		if !bytes.Equal(out, pcm(0, 0)) {
			t.Fatal("fault did not stay muted")
		}
	}
}

func TestRouteConcurrentStop(t *testing.T) {
	r, _ := newBypassRoute(2, 1, 256)
	in := bytes.Repeat(pcm(-.5, .25), 256)
	out := make([]byte, len(in))
	stereo := bytes.Repeat(pcm(.25, .25), 256)
	silence := make([]byte, len(out))
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 500 {
			r.data(out, in, 256)
			if !bytes.Equal(out, silence) && !bytes.Equal(out, stereo) {
				t.Error("partial block")
				return
			}
		}
	}()
	for i := range 1000 {
		r.active.Load().SetMuted(i%2 == 0)
	}
	r.active.Load().SetMuted(true)
	<-done
	r.data(out, in, 256)
	if !bytes.Equal(out, silence) {
		t.Fatal("not muted")
	}
}

func BenchmarkRoute(b *testing.B) {
	r, _ := newBypassRoute(2, 1, 256)
	in := bytes.Repeat(pcm(-.5, .25), 256)
	out := make([]byte, len(in))
	r.active.Load().SetMuted(false)
	b.ReportAllocs()
	for b.Loop() {
		r.data(out, in, 256)
	}
}

func TestRouteMeters(t *testing.T) {
	r, err := newBypassRoute(2, 1, 256)
	if err != nil {
		t.Fatal(err)
	}
	r.active.Load().SetGains(-20, -20)
	out := make([]byte, 24)
	// The unselected channel and invalid values must not affect the peak.
	r.data(out, pcm(2, -1, 2, float32(math.NaN()), 2, float32(math.Inf(-1))), 3)
	r.data(out[:8], pcm(2, .25), 1)
	if got := r.active.Load().TakePeaks(); got != (dsp.Peaks{Input: 1}) || !bytes.Equal(out, make([]byte, 24)) {
		t.Fatalf("muted %+v, %x", got, out)
	}
	if got := r.active.Load().TakePeaks(); got != (dsp.Peaks{}) {
		t.Fatal(got)
	}
	r.active.Load().SetMuted(false)
	r.data(out[:8], pcm(2, -.75), 1)
	got := r.active.Load().TakePeaks()
	if got.Input != .75 || math.Abs(float64(got.Output)-.0075) > 1e-8 {
		t.Fatal(got)
	}
	r.stopped.Store(true)
	r.data(out[:8], pcm(2, 1), 1)
	if got := r.active.Load().TakePeaks(); got != (dsp.Peaks{}) {
		t.Fatal(got)
	}
}

func TestNAMMeterTaps(t *testing.T) {
	r, err := newNAMRoute(1, 0, 64, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	out := make([]byte, 8)
	r.data(out, pcm(-1.25), 1)
	if got := r.active.Load().TakePeaks(); got != (dsp.Peaks{Input: 1.25}) {
		t.Fatal(got)
	}
	r.active.Load().SetMuted(false)
	r.data(out, pcm(-.5), 1)
	if got := r.active.Load().TakePeaks(); got != (dsp.Peaks{Input: .5, Output: 1}) {
		t.Fatal(got)
	}
	r.active.Load().SetGains(0, -20)
	r.data(out, pcm(-.5), 1)
	if got := r.active.Load().TakePeaks(); got != (dsp.Peaks{Input: .5, Output: .1}) {
		t.Fatal(got)
	}
}
