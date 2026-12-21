package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func stereoRig(t testing.TB, left, right float32) dsp.Rig {
	t.Helper()
	rig := testIRRig(t, 1, []float32{left, right})
	rig.Blocks = rig.Blocks[1:]
	return rig
}

func TestStereoRoute(t *testing.T) {
	m := prepared(t, stereoRig(t, .5, -2))
	r, err := newRoute(2, 0, 512, m)
	if err != nil {
		t.Fatal(err)
	}
	in := bytes.Repeat(pcm(.25, 1), 512)
	out := make([]byte, len(in))
	check := func(n int, l, rgt float32) {
		t.Helper()
		r.data(out[:n*8], in[:n*8], uint32(n))
		if r.halted() || !bytes.Equal(out[:n*8], bytes.Repeat(pcm(l, rgt), n)) {
			t.Fatalf("%d frames, first pair %x", n, out[:8])
		}
	}
	check(17, 0, 0)
	m.SetMuted(false)
	for _, n := range []int{1, 17, 64, 65, 128, 256, 512} {
		check(n, .125, -.5)
	}
	if got := m.TakePeaks(); got != (dsp.Peaks{Input: .25, Output: .5}) {
		t.Fatal(got)
	}
	if got := testing.AllocsPerRun(100, func() { r.data(out, in, 512) }); got != 0 || r.halted() {
		t.Fatal(got)
	}
	m.SetBypass(true)
	r.data(out[:240*8], in[:240*8], 240)
	check(17, .25, .25)
	m.SetBypass(false)
	m.ToggleTuner()
	check(17, .25, .25)
	m.SetMuted(true)
	check(65, 0, 0)
}

func TestStereoLiveStageBypass(t *testing.T) {
	m := prepared(t, stereoRig(t, .5, -2))
	m.SetMuted(false)
	var l, r [256]float32
	if !m.Process(l[:1], nil) {
		t.Fatal("prime")
	}
	e := m.Settings()
	e.Blocks[0].Bypass = true
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	for i := range l {
		l[i] = .25
	}
	if ok, muted := m.ProcessStereoGeneration(l[:], r[:], l[:], m.Generation()); !ok || muted {
		t.Fatal("switch")
	}
	// Exact midpoint and full dry on both sides of the fade boundary.
	if l[119] != .1875 || r[119] != -.125 || l[239] != .25 || r[239] != .25 || l[255] != .25 || r[255] != .25 {
		t.Fatal(l[119], r[119], l[239], r[239], l[255], r[255])
	}
	// A wet overflow during re-entry must silence the entire stereo block.
	e.Blocks[0].Bypass = false
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	l[1] = math.MaxFloat32
	if ok, _ := m.ProcessStereoGeneration(l[:], r[:], l[:], m.Generation()); ok || l != [256]float32{} || r != [256]float32{} {
		t.Fatal("fault during fade")
	}
}

func TestStereoTail(t *testing.T) {
	rig := testIRRig(t, 514, []float32{1, 0})
	rig.Blocks = rig.Blocks[1:]
	path := rig.Blocks[0].File
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(data[len(data)-4:], math.Float32bits(-1))
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 17, 64, 128, 256, 512, 1025} {
		m := prepared(t, rig)
		m.SetMuted(false)
		l, r := make([]float32, 1025), make([]float32, 1025)
		l[0] = .5
		for i := 0; i < len(l); i += n {
			end := min(i+n, len(l))
			if ok, muted := m.ProcessStereoGeneration(l[i:end], r[i:end], l[i:end], m.Generation()); !ok || muted {
				t.Fatal(n, i)
			}
		}
		if l[0] != .5 || r[513] != -.5 {
			t.Fatal(n, l[0], r[513])
		}
		l[0], r[513] = 0, 0
		if slices.ContainsFunc(l, nonzero) || slices.ContainsFunc(r, nonzero) {
			t.Fatal("leak", n)
		}
	}
	m := prepared(t, rig)
	m.SetMuted(false)
	mono := make([]float32, 1025)
	mono[0] = .5
	if !m.Process(mono, mono) || mono[0] != .25 || mono[513] != -.25 {
		t.Fatal("mono fold-down")
	}
	for _, mute := range []bool{false, true} {
		m := prepared(t, rig)
		m.SetMuted(false)
		x := []float32{.5}
		if !m.Process(x, x) {
			t.Fatal("impulse")
		}
		m.SetMuted(mute)
		edit := m.Settings()
		edit.Blocks[0].Bypass = !mute
		if err := m.UpdateEffects(edit); err != nil {
			t.Fatal(err)
		}
		clear(x)
		if !m.Process(x, x) {
			t.Fatal("bypass")
		}
		edit.Blocks[0].Bypass = false
		if err := m.UpdateEffects(edit); err != nil {
			t.Fatal(err)
		}
		clear(mono)
		if !m.Process(mono, mono) || slices.ContainsFunc(mono, nonzero) {
			t.Fatal("tail replay", mute)
		}
	}
}

func nonzero(v float32) bool { return v != 0 }

func TestStereoFault(t *testing.T) {
	for _, levels := range [][2]float32{{1, math.MaxFloat32}, {math.MaxFloat32, 1}} {
		rig := stereoRig(t, levels[0], levels[1])
		r, err := newRoute(1, 0, 3, prepared(t, rig))
		if err != nil {
			t.Fatal(err)
		}
		r.active.Load().SetMuted(false)
		for _, in := range [][]byte{pcm(.1, .1, 2), pcm(.1, .1, .1)} {
			out := bytes.Repeat([]byte{1}, 24)
			r.data(out, in, 3)
			if r.fault.Load() != faultInference || !bytes.Equal(out, make([]byte, 24)) {
				t.Fatal(levels, out)
			}
		}
	}
	rig := testIRRig(t, 1, []float32{1, -1})
	slices.Reverse(rig.Blocks)
	if _, err := rig.Prepare(); err == nil {
		t.Fatal("non-terminal stereo IR accepted")
	}
}

func TestStereoTransition(t *testing.T) {
	r, err := newRoute(1, 0, 512, prepared(t, stereoRig(t, 1, -1)))
	if err != nil {
		t.Fatal(err)
	}
	old := r.active.Load()
	old.SetMuted(false)
	next := prepared(t, stereoRig(t, -1, 2))
	poll := r.startFade(t.Context(), old, next)
	r.pending.Load().deadline = time.Second
	in, out := bytes.Repeat(pcm(.25), 512), make([]byte, 4096)
	for block := range 3 {
		r.data(out, in, 512)
		for i := range 512 {
			f := float64(min(overlapSamples, block*512+i+1)) / overlapSamples
			for c, want := range []float32{float32(.25*(1-f) - .25*f), float32(-.25*(1-f) + .5*f)} {
				got := math.Float32frombits(binary.NativeEndian.Uint32(out[8*i+4*c:]))
				if got != want {
					t.Fatal(block, i, c, got, want)
				}
			}
		}
	}
	if done, applied := poll(); !done || !applied {
		t.Fatal("stereo transition")
	}
}

func TestStereoBudget(t *testing.T) {
	measureRoute(t, "NAM+stereo256", prepared(t, testIRRig(t, 256, []float32{1, -.5})), false)
	if os.Getenv("FRETTY_LONG_BUDGET") == "1" {
		measureRoute(t, "NAM+stereo4096", prepared(t, testIRRig(t, 4096, []float32{1, -.5})), false)
	}
}

func BenchmarkStereoRoute(b *testing.B) {
	for _, n := range []int{64, 128, 256, 512} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := prepared(b, testIRRig(b, 256, []float32{1, -.5}))
			r, err := newRoute(2, 0, n, m)
			if err != nil {
				b.Fatal(err)
			}
			m.SetMuted(false)
			in := bytes.Repeat(pcm(.1, 0), n)
			out := make([]byte, len(in))
			b.ReportAllocs()
			for b.Loop() {
				r.data(out, in, uint32(n))
			}
			if r.halted() {
				b.Fatal("fault")
			}
		})
	}
}

// Compare each side to an independent mono chain. This catches double
// advancement of shared NAM, gate, gain ramps and the click clock.
func TestStereoEffects(t *testing.T) {
	makeModel := func(gains ...float32) *dsp.Mono {
		rig := testIRRig(t, 3, gains)
		enableEffects(&rig)
		rig.Blocks[1].Mix = .75
		m := prepared(t, rig)
		m.SetMuted(false)
		m.SetMetronome(120)
		return m
	}
	stereo, left, right := makeModel(.75, -.5), makeModel(.75), makeModel(-.5)
	for j, n := range []int{17, 64, 512, 128, 256, 1, 512, 256} {
		src := make([]float32, n)
		for i := range src {
			src[i] = float32(.2 * math.Sin(float64(i+j)))
		}
		for _, m := range []*dsp.Mono{stereo, left, right} {
			m.SetBypass(j == 2 || j == 3)
			if j == 1 {
				m.SetGainTarget(-3, -6)
			}
		}
		l, r, want := make([]float32, n), make([]float32, n), make([]float32, n)
		if ok, muted := stereo.ProcessStereoGeneration(l, r, src, stereo.Generation()); !ok || muted {
			t.Fatal("stereo", j)
		}
		if !left.Process(want, src) || !slices.Equal(l, want) {
			t.Fatal("left", j)
		}
		if !right.Process(want, src) || !slices.Equal(r, want) {
			t.Fatal("right", j)
		}
	}
}

// A new rig can fail on just its right output while the current mono
// signal is valid. Do not publish the mixed block or adopt the failed rig.
func TestStereoTransitionFault(t *testing.T) {
	r, err := newBypassRoute(1, 0, 128)
	if err != nil {
		t.Fatal(err)
	}
	old := r.active.Load()
	old.SetMuted(false)
	next := prepared(t, stereoRig(t, 1, math.MaxFloat32))
	if r.startFade(t.Context(), old, next) == nil {
		t.Fatal("fade not started")
	}
	in := bytes.Repeat(pcm(.25), 128)
	binary.NativeEndian.PutUint32(in[len(in)-4:], math.Float32bits(2))
	out := bytes.Repeat([]byte{255}, 128*8)
	r.data(out, in, 128)
	if r.fault.Load() != faultInference || r.active.Load() != old || !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("failed stereo transition produced audio or changed the active rig")
	}
}

func TestStandaloneCabStereo(t *testing.T) {
	rig := testIRRig(t, 1024, []float32{.5, -.25})
	m, err := dsp.LoadSessionNAM(rig.Blocks[0].File, "", true)
	if err != nil {
		t.Fatal(err)
	}
	cab, err := m.WithCabIR(rig.Blocks[1].File, "")
	if err != nil {
		t.Fatal(err)
	}
	if !cab.HasStereoIR() || !cab.Muted() {
		t.Fatal("stereo or mute")
	}
	render := func(m *dsp.Mono, step int) []byte {
		r, err := newRoute(2, 0, 512, m)
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		in := bytes.Repeat(pcm(.25, 0), 2048)
		out := make([]byte, len(in))
		for i := 0; i < 2048; i += step {
			n := min(step, 2048-i)
			r.data(out[i*8:(i+n)*8], in[i*8:(i+n)*8], uint32(n))
		}
		if r.halted() {
			t.Fatal("fault")
		}
		return out
	}
	got := render(cab, 17)
	ref := render(prepared(t, rig), 128)
	if !bytes.Equal(got, ref) || bytes.Equal(got[:4], got[4:8]) {
		t.Fatal("stereo response")
	}
}
