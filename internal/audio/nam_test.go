package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"strconv"
	"testing"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func newNAMRoute(channels, channel, frames int, data []byte) (*route, error) {
	mono, err := dsp.NewNAM(data)
	if err != nil {
		return nil, err
	}
	return newRoute(channels, channel, frames, mono)
}

func syntheticNAM(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestNAMRoute(t *testing.T) {
	data := syntheticNAM(t)
	r, err := newNAMRoute(2, 0, 256, data)
	if err != nil {
		t.Fatal(err)
	}
	// Compare the interleaved route to uninterrupted raw mono inference.
	f, err := nam.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := f.New()
	if err != nil {
		t.Fatal(err)
	}
	blocks := []struct {
		frames int
		muted  bool
	}{{17, true}, {256, false}, {1, false}, {17, false}, {256, true}, {17, false}}
	var input, mono []float32
	for _, b := range blocks {
		for i := range b.frames {
			x := float32(.4 * math.Cos(2*math.Pi*440*float64(len(mono))/48000))
			switch i {
			case 3:
				x = float32(math.NaN())
			case 4:
				x = float32(math.Inf(1))
			case 5:
				x = float32(math.Inf(-1))
			}
			input = append(input, x, 1)
			if b.muted || math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
				x = 0
			}
			mono = append(mono, x)
		}
	}
	want := make([]float32, len(mono))
	ref.Process(mono, want)
	in := pcm(input...)
	out := bytes.Repeat([]byte{0xff}, len(in))
	offset := 0
	for j, b := range blocks {
		if j > 0 {
			r.active.Load().SetMuted(b.muted)
		}
		end := offset + b.frames
		r.data(out[offset*8:end*8], in[offset*8:end*8], uint32(b.frames))
		if b.muted {
			clear(want[offset:end])
		}
		offset = end
	}
	if r.fault.Load() != 0 || !bytes.Equal(in, pcm(input...)) {
		t.Fatal("route fault or modified input")
	}
	for i, x := range want {
		for ch := range 2 {
			if binary.NativeEndian.Uint32(out[i*8+ch*4:]) != math.Float32bits(x) {
				t.Fatalf("frame %d channel %d: want %g", i, ch, x)
			}
		}
	}
}

const doubleGainModel = `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[2]}`

func TestNAMRouteFault(t *testing.T) {
	if r, err := newNAMRoute(2, 0, 256, nil); err == nil || r != nil {
		t.Fatal("missing model enabled bypass")
	}
	// Finite input and weight whose product overflows float32.
	r, err := newNAMRoute(1, 0, 2, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range []float32{math.MaxFloat32, .25} {
		r.active.Load().SetMuted(false)
		out := bytes.Repeat([]byte{255}, 16)
		r.data(out, pcm(.5, x), 2)
		if r.fault.Load() != faultInference || !bytes.Equal(out, make([]byte, 16)) {
			t.Fatal("model fault did not silence entire stream")
		}
	}
}

func TestNAMConcurrentStop(t *testing.T) {
	r, err := newNAMRoute(2, 1, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	in := bytes.Repeat(pcm(-.5, .25), 256)
	out := make([]byte, len(in))
	started, done := make(chan struct{}), make(chan struct{})
	r.analysis = &analysis{}
	join := r.analysis.start()
	r.analysis.setActive(true)
	defer join()
	r.active.Load().ToggleTuner()
	r.active.Load().SetMuted(false)
	go func() {
		defer close(done)
		r.data(out, in, 256)
		close(started)
		for !r.stopped.Load() {
			r.data(out, in, 256)
		}
		r.data(out, in, 256)
	}()
	<-started
	for i := range 1000 {
		r.active.Load().ToggleTuner()
		r.active.Load().SetGains(i%13, -i%61)
		r.active.Load().TakePeaks()
		r.active.Load().SetMuted(i%2 == 0)
	}
	r.active.Load().SetMuted(true)
	r.stopped.Store(true)
	<-done
	if r.fault.Load() != 0 || !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("unexpected output after stop")
	}
}

func TestNAMRouteAllocs(t *testing.T) {
	r, err := newNAMRoute(2, 0, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	in := bytes.Repeat(pcm(.25, -.5), 256)
	out := make([]byte, len(in))
	r.active.Load().SetGains(-3, 2)
	for _, muted := range []bool{false, true} {
		r.active.Load().SetMuted(muted)
		if n := testing.AllocsPerRun(100, func() { r.data(out, in, 256) }); n != 0 || r.fault.Load() != 0 {
			t.Fatalf("muted=%v allocs=%g fault=%d", muted, n, r.fault.Load())
		}
	}
}

func BenchmarkNAMRoute(b *testing.B) {
	for _, n := range []int{64, 128, 256, 512} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			r, err := newNAMRoute(2, 0, n, syntheticNAM(b))
			if err != nil {
				b.Fatal(err)
			}
			in := bytes.Repeat(pcm(.25, -.5), n)
			out := make([]byte, len(in))
			r.active.Load().SetGains(-3, 2)
			r.active.Load().SetMuted(false)
			b.ReportAllocs()
			for b.Loop() {
				r.data(out, in, uint32(n))
			}
			if r.fault.Load() != 0 {
				b.Fatal("route fault")
			}
		})
	}
}

func TestNAMRouteBypass(t *testing.T) {
	r, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	r.active.Load().SetGains(-20, 0)
	in := bytes.Repeat(pcm(1), 256)
	out := make([]byte, 256*8)
	block := func(n int, want float32) {
		t.Helper()
		r.data(out[:n*8], in[:n*4], uint32(n))
		if !bytes.Equal(out[(n-1)*8:n*8], pcm(want, want)) || r.fault.Load() != 0 {
			t.Fatalf("want %g, got %v", want, out[(n-1)*8:n*8])
		}
	}
	r.active.Load().SetMuted(false)
	block(256, .2)
	r.active.Load().SetBypass(true)
	block(120, .15)
	block(120, .1)
	r.active.Load().TakePeaks()
	block(256, .1)
	if p := r.active.Load().TakePeaks(); p.Input != 1 || p.Output != .1 {
		t.Fatal(p)
	}
	if n := testing.AllocsPerRun(100, func() { r.data(out, in, 256) }); n != 0 {
		t.Fatalf("%g allocs/op", n)
	}
	r.active.Load().SetBypass(false)
	block(256, .2)
	r.active.Load().SetMuted(true)
	r.active.Load().SetBypass(true)
	block(17, 0)
	r.active.Load().SetMuted(false)
	block(17, .1)
}

func TestNAMDryRamp(t *testing.T) {
	r, err := newNAMRoute(1, 0, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	in := make([]float32, 256)
	for i := range in {
		in[i] = 1
	}
	out := make([]byte, 256*8)
	r.active.Load().SetBypass(true)
	r.active.Load().SetGains(-60, 0)
	r.data(out, pcm(in...), 256)
	r.active.Load().SetMuted(false)
	for i := range 2 {
		if i == 1 {
			r.active.Load().ToggleTuner()
			r.active.Load().SetBypass(false)
		}
		r.active.Load().SetGainTarget(-60*i, -60*(1-i))
		for _, n := range []int{17, 223, 1} {
			r.data(out[:8*n], pcm(in[:n]...), uint32(n))
			for j := range n {
				x := binary.NativeEndian.Uint32(out[8*j:])
				if x != binary.NativeEndian.Uint32(out[8*j+4:]) || math.Abs(float64(math.Float32frombits(x))-.001) > 1e-9 {
					t.Fatal(i, j, x)
				}
			}
		}
	}
}

func TestNAMRampSwitchAllocation(t *testing.T) {
	r, err := newNAMRoute(1, 0, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	in := bytes.Repeat(pcm(.25), 256)
	out := make([]byte, 256*8)
	r.active.Load().SetMuted(false)
	i := 0
	allocs := testing.AllocsPerRun(100, func() {
		i++
		r.active.Load().SetGainTarget(-i%30, i%10)
		r.active.Load().SetBypass(i%4 == 0)
		r.active.Load().ToggleTuner()
		r.data(out, in, 256)
	})
	if allocs != 0 || r.fault.Load() != 0 {
		t.Fatal(allocs, r.fault.Load())
	}
}
