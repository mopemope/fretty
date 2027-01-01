package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestClickRoute(t *testing.T) {
	r, err := newNAMRoute(2, 1, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	r.analysis = &analysis{}
	r.active.Load().SetMuted(false)
	r.active.Load().SetMetronome(120)
	in := bytes.Repeat(pcm(.8, .125), 256)
	out := make([]byte, 256*8)
	r.data(out, in, 256)
	peaks := r.active.Load().TakePeaks()
	first := math.Float32frombits(binary.NativeEndian.Uint32(out))
	if first != .25+float32(.192) || peaks.Input != .125 || peaks.Output != first || r.analysis.write.Load() != 0 {
		t.Fatal(first, peaks)
	}
	for i := range 256 {
		if !bytes.Equal(out[i*8:i*8+4], out[i*8+4:i*8+8]) {
			t.Fatal(i)
		}
	}
	r.active.Load().ToggleTuner()
	r.active.Load().SetMetronome(120)
	r.data(out, in, 256)
	if r.analysis.slots[0].samples[0] != .125 || !bytes.Equal(out[255*8:], pcm(.125, .125)) {
		t.Fatal("tuner")
	}
	r.active.Load().ToggleTuner()
	r.active.Load().SetMetronome(120)
	copy(in[255*8:], pcm(0, math.MaxFloat32))
	for range 2 {
		r.data(out, in, 256)
		if r.fault.Load() != faultInference || !bytes.Equal(out, make([]byte, len(out))) {
			t.Fatal("fault")
		}
		clear(in)
	}
}

// Exercise the full route with an active burst and a new gain ramp on
// every block, including PRE/POST publication and stereo duplication.
func clickRouteLoop(t testing.TB) func() {
	r, err := newNAMRoute(2, 0, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	r.analysis = &analysis{}
	r.active.Load().SetMuted(false)
	in := bytes.Repeat(pcm(.25, .5), 256)
	out := make([]byte, 256*8)
	db := -20
	return func() {
		r.active.Load().SetMetronome(0)
		r.active.Load().SetMetronome(137)
		r.active.Load().SetGainTarget(db, -20-db)
		db = -20 - db
		if ok, muted := r.process(out, in, 256); !ok || muted {
			t.Fatal("route failed")
		}
	}
}
func TestClickRouteAllocation(t *testing.T) {
	if n := testing.AllocsPerRun(100, clickRouteLoop(t)); n != 0 {
		t.Fatal(n)
	}
}
func BenchmarkClickRoute(b *testing.B) {
	run := clickRouteLoop(b)
	b.ReportAllocs()
	for b.Loop() {
		run()
	}
}

func TestRockRoute(t *testing.T) {
	r, err := newNAMRoute(2, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	m := r.active.Load()
	m.SetMuted(false)
	m.SetRockDrums(137)
	in, out := make([]byte, 256*8), make([]byte, 256*8)
	r.data(out, in, 256)
	peaks := m.TakePeaks()
	// First kick plus hat at 0 dB, bounded by 4 * (.043 + .006).
	if peaks.Input != 0 || peaks.Output < .15 || peaks.Output > .196 {
		t.Fatal(peaks)
	}
	for i := range 256 {
		if !bytes.Equal(out[i*8:i*8+4], out[i*8+4:i*8+8]) {
			t.Fatal(i)
		}
	}
	m.SetMuted(true)
	r.data(out, in, 256)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("drums after mute")
	}
}

func TestRhythmLimit(t *testing.T) {
	for _, drums := range []bool{false, true} {
		r, err := newBypassRoute(1, 0, 256)
		if err != nil {
			t.Fatal(err)
		}
		m := r.active.Load()
		m.SetMuted(false)
		if drums {
			m.SetRockDrums(120)
		} else {
			m.SetMetronome(120)
		}
		in, out := bytes.Repeat(pcm(.99), 256), make([]byte, 256*8)
		r.data(out, in, 256)
		p := m.TakePeaks()
		if !p.RhythmLimited || p.Output != math.Nextafter32(1, 0) || p.Input != .99 {
			t.Fatal(drums, p)
		}
		m.SetMetronome(0)
		r.data(out, in, 256)
		if p := m.TakePeaks(); p.RhythmLimited || p.Output != .99 {
			t.Fatal(p)
		}
		m.SetMetronome(120)
		r.data(out, bytes.Repeat(pcm(1.1), 256), 256)
		if p := m.TakePeaks(); p.RhythmLimited || p.Output != 1.1 {
			t.Fatal(p)
		}
	}
}
