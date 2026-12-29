package audio

import (
	"bytes"
	"math"
	"slices"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
)

func (r *route) configureRoom(percent int) {
	r.configureAmbience(config.Audio{RoomPercent: percent})
}

func newRoom(mix float32) *stereoRoom { return timedRoom(mix, config.DefaultRoomDecayMS, 0) }

func TestRoomTiming(t *testing.T) {
	render := func(decay, pre, n int) []float32 {
		r := timedRoom(.25, decay, pre)
		left, right := make([]float32, 48000), make([]float32, 48000)
		left[0] = 1
		for i := 0; i < len(left); i += n {
			end := min(i+n, len(left))
			if !r.process(left[i:end], right[i:end], false) {
				t.Fatal("fault")
			}
		}
		if left[0] != .75 || right[0] != 0 {
			t.Fatal("dry delayed")
		}
		return left
	}
	short := render(600, 0, 128)
	delayed := render(600, 25, 17)
	const shift = 25 * 48
	if !slices.Equal(short[1:len(short)-shift], delayed[1+shift:]) || slices.Max(delayed[1:shift+1]) != 0 || slices.Min(delayed[1:shift+1]) != 0 {
		t.Fatal("wet timing")
	}
	if !slices.Equal(short, render(0, 0, 63)) || slices.Max(render(3000, 0, 128)[40000:]) <= slices.Max(short[40000:]) {
		t.Fatal("decay")
	}
	r := timedRoom(1, 4000, 150)
	var x, y [128]float32
	x[0] = 1
	r.process(x[:], y[:], false)
	r.resetMuted(false)
	if alloc := testing.AllocsPerRun(110, func() {
		if !r.process(x[:], y[:], false) || x != [128]float32{} || y != [128]float32{} {
			t.Fatal("stale predelay")
		}
	}); alloc != 0 {
		t.Fatal(alloc)
	}
}

func BenchmarkLiveNAM(b *testing.B) {
	for _, mode := range []string{"1x", "2x", "2x-room", "4x-room"} {
		b.Run(mode, func(b *testing.B) {
			spec := testRig(b, 1, 1)
			m := prepared(b, spec)
			if mode != "1x" {
				var err error
				factor := 2
				if mode == "4x-room" {
					factor = 4
				}
				m, err = new(dsp.RigBuilder).PrepareFactor(spec, factor)
				if err != nil {
					b.Fatal(err)
				}
			}
			r, err := newRoute(2, 0, 256, m)
			if err != nil {
				b.Fatal(err)
			}
			if mode == "2x-room" || mode == "4x-room" {
				r.configureRoom(8)
			}
			m.SetMuted(false)
			in, out := make([]byte, 2048), make([]byte, 2048)
			copy(in, pcm(.2))
			b.ReportAllocs()
			for b.Loop() {
				r.data(out, in, 256)
			}
			if r.halted() {
				b.Fatal("fault")
			}
		})
	}
}

func TestStereoRoom(t *testing.T) {
	render := func(n int) []float32 {
		r := newRoom(.08)
		x := make([]float32, 48000)
		x[0] = 1
		y := make([]float32, len(x))
		y[0] = 1
		for i := 0; i < len(x); i += n {
			end := min(len(x), i+n)
			if !r.process(x[i:end], y[i:end], false) {
				t.Fatal("fault")
			}
		}
		if x[0] != .92 || y[0] != .92 || slices.Equal(x, y) || slices.Max(x[1:600]) != 0 || slices.Max(x[600:4000]) <= 0 || slices.Max(x[40000:]) > 1e-5 {
			t.Fatal("impulse response")
		}
		return append(x, y...)
	}
	if !slices.Equal(render(256), render(17)) {
		t.Fatal("block dependence")
	}
}

func TestLiveRoomMute(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 256)
	r.configureRoom(8)
	m := r.active.Load()
	m.SetMuted(false)
	in, out := make([]byte, 1024), make([]byte, 2048)
	copy(in, pcm(.5))
	r.data(out, in, 256)
	clear(in)
	m.SetMuted(true)
	r.data(out, in, 256)
	m.SetMuted(false)
	if testing.AllocsPerRun(100, func() {
		r.data(out, in, 256)
		if !bytes.Equal(out, make([]byte, 2048)) || r.halted() {
			t.Fatal("stale tail")
		}
	}) != 0 {
		t.Fatal("allocations")
	}
}

func TestLiveRoomRhythmAndFault(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 256)
	r.configureRoom(100)
	m := r.active.Load()
	m.SetMuted(false)
	m.SetMetronome(120)
	in, out := make([]byte, 1024), make([]byte, 2048)
	r.data(out, in, 256)
	if !bytes.Equal(out[:8], pcm(.192, .192)) || m.TakePeaks().Output != .192 {
		t.Fatal("wet click or POST")
	}
	m.ToggleTuner()
	copy(in[255*4:], pcm(.25))
	r.data(out, in, 256)
	if !bytes.Equal(out[255*8:], pcm(.25, .25)) {
		t.Fatal("wet tuner")
	}
	m.ToggleTuner()
	copy(in, pcm(math.MaxFloat32, -math.MaxFloat32))
	r.data(out, in, 256)
	if r.fault.Load() != faultInference || !bytes.Equal(out, make([]byte, 2048)) {
		t.Fatal("nonfinite room")
	}
}

// A bypass fade can finish exactly at a block boundary. Returning to wet
// immediately must never resurrect the old impulse.
func TestStereoRoomBypassBoundary(t *testing.T) {
	for _, n := range []int{1, 17, 240, 256} {
		room := newRoom(.08)
		var x, y [512]float32
		x[0] = 1
		room.process(x[:1], y[:1], false)
		clear(x[:])
		clear(y[:])
		for pos := 0; pos < 240; pos += n {
			room.process(x[:min(n, 240-pos)], y[:min(n, 240-pos)], true)
		}
		for range 4 {
			if !room.process(x[:], y[:], false) || x != [512]float32{} || y != [512]float32{} {
				t.Fatal("old room replayed", n)
			}
		}
	}
}

// With a unit impulse, each channel's first reflection is followed by
// echoes from both all-pass stages before the first feedback return.
func TestStereoRoomDiffusion(t *testing.T) {
	for ch, delays := range [2][2]int{{113, 173}, {127, 193}} {
		var x, y [1200]float32
		start := 727
		if ch == 0 {
			x[0] = 1
		} else {
			y[0] = 1
			start = 911
		}
		if !newRoom(1).process(x[:], y[:], false) {
			t.Fatal("fault")
		}
		if slices.IndexFunc(x[:], func(v float32) bool { return v != 0 }) != start {
			t.Fatal("changed onset", ch)
		}
		for _, d := range delays {
			// All-pass echo is opposite in polarity to the initial reflection.
			if x[start+d] > -0.04 {
				t.Fatal(ch, d, x[start+d])
			}
		}
	}
}

// An overflowing delayed value must fault in the block that writes it.
func TestRoomDiffuserOverflow(t *testing.T) {
	for _, room := range []*stereoRoom{newRoom(1), timedRoom(1, 600, 25)} {
		p := &room.diffusers[0][0]
		p.filled = len(p.data)
		p.data[0] = math.MaxFloat32
		if room.process([]float32{math.MaxFloat32}, []float32{0}, false) {
			t.Fatal("invalid feedback stored with pre-delay", len(room.pre))
		}
	}
}

func TestRegressionMutedRoomAlignsDry(t *testing.T) {
	r, err := newBypassRoute(1, 0, 256)
	if err != nil {
		t.Fatal(err)
	}
	r.configureRoom(100)
	m := r.active.Load()
	m.SetMuted(true)
	in, out := make([]byte, 1024), make([]byte, 2048)
	copy(in, pcm(.25))
	m.ToggleTuner()
	r.data(out, in, 256)
	m.SetMuted(false)
	r.data(out, in, 256)
	if !bytes.Equal(out[:8], pcm(.25, .25)) {
		t.Fatal("first unmuted tuner sample was not dry")
	}
	m.SetMuted(true)
	m.ToggleTuner()
	r.data(out, in, 256)
	m.SetMuted(false)
	r.data(out, in, 256)
	if !bytes.Equal(out[:8], pcm(0, 0)) {
		t.Fatal("first unmuted wet sample leaked dry Room input")
	}
}
