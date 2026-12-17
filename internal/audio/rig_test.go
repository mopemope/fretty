package audio

import (
	"bytes"
	"encoding/binary"
	"github.com/mopemope/fretty.go/internal/dsp"
	"math"
	"os"
	"strconv"
	"testing"
)

func testRig(t testing.TB, n int, gain float32) dsp.Rig {
	return testIRRig(t, n, []float32{gain})
}

func testIRRig(t testing.TB, n int, gains []float32) dsp.Rig {
	stride := 4 * len(gains)
	path := t.TempDir() + "/cab.wav"
	w := make([]byte, 44+n*stride)
	copy(w, "RIFF")
	copy(w[8:], "WAVEfmt ")
	copy(w[36:], "data")
	for i, v := range map[int]int{4: len(w) - 8, 16: 16, 20: 3, 22: len(gains), 24: 48000, 28: 48000 * stride, 32: stride, 34: 32, 40: n * stride} {
		if i == 20 || i == 22 || i == 32 || i == 34 {
			binary.LittleEndian.PutUint16(w[i:], uint16(v))
		} else {
			binary.LittleEndian.PutUint32(w[i:], uint32(v))
		}
	}
	for i, gain := range gains {
		binary.LittleEndian.PutUint32(w[44+4*i:], math.Float32bits(gain))
	}
	if err := os.WriteFile(path, w, 0600); err != nil {
		t.Fatal(err)
	}
	return dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1}, {ID: "cab", Kind: "ir", File: path, Mix: 1}}}
}
func prepared(t testing.TB, s dsp.Rig) *dsp.Mono {
	m, err := s.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	return m
}
func TestRigProbeLateOverflow(t *testing.T) {
	s := testRig(t, 513, 0)
	s.Blocks = s.Blocks[1:]
	b := &s.Blocks[0]
	b.InDB, b.OutDB = 12, 12
	data, err := os.ReadFile(b.File)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(data[len(data)-4:], math.Float32bits(math.MaxFloat32))
	if err := os.WriteFile(b.File, data, 0600); err != nil {
		t.Fatal(err)
	}
	m := prepared(t, s)
	m.SetMuted(false)
	if m.ProbeRig() {
		t.Fatal("missed overflow at tap 513")
	}
}

func TestRigRoute(t *testing.T) {
	s := testRig(t, 3, 1)
	m := prepared(t, s)
	ref, err := dsp.NewNAM(syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []int{1, 17, 64, 128, 256, 512, 3} {
		x, y := make([]float32, n), make([]float32, n)
		for i := range x {
			x[i] = .25
			y[i] = .25
		}
		if !m.Process(x, x) || !ref.Process(y, y) {
			t.Fatal("fault")
		}
		for i := range x {
			if x[i] != y[i] || n == 1 && x[i] != 0 {
				t.Fatal(i)
			}
		}
		m.SetMuted(false)
		ref.SetMuted(false)
	}
	s = testRig(t, 2, 2)
	m = prepared(t, s)
	m.ToggleTuner()
	x := make([]float32, 512)
	if !m.Process(x, x) {
		t.Fatal("fault")
	}
	m.SetMuted(false)
	for i := range x {
		x[i] = .25
	}
	if !m.Process(x, x) {
		t.Fatal("fault")
	}
	for _, v := range x {
		if v != .25 {
			t.Fatal(v)
		}
	}
	s = testRig(t, 1, math.MaxFloat32)
	s.Blocks = s.Blocks[1:]
	r, err := newRoute(1, 0, 2, prepared(t, s))
	if err != nil {
		t.Fatal(err)
	}
	r.active.Load().SetMuted(false)
	out := bytes.Repeat([]byte{1}, 16)
	r.data(out, pcm(.25, 2), 2)
	if !r.halted() || !bytes.Equal(out, make([]byte, 16)) {
		t.Fatal(out)
	}
}
func TestRigBudget(t *testing.T) {
	s := testRig(t, 256, 1)
	measureRoute(t, "NAM+256", prepared(t, s), false)
	s.Blocks[1] = s.Blocks[0]
	s.Blocks[1].ID = "second"
	measureRoute(t, "2 NAM", prepared(t, s), false)
	if os.Getenv("FRETTY_LONG_BUDGET") == "1" {
		measureRoute(t, "NAM+4096", prepared(t, testRig(t, 4096, 1)), false)
	}
}
func BenchmarkRig(b *testing.B) {
	for _, n := range []int{64, 128, 256, 512} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			r, err := newRoute(2, 0, n, prepared(b, testRig(b, 256, 1)))
			if err != nil {
				b.Fatal(err)
			}
			in := bytes.Repeat(pcm(.1, 0), n)
			out := make([]byte, len(in))
			r.active.Load().SetMuted(false)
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

func effectsRig(t testing.TB) *dsp.Mono {
	s := testRig(t, 256, 1)
	enableEffects(&s)
	return prepared(t, s)
}

func enableEffects(s *dsp.Rig) {
	s.Gate = dsp.DefaultGate()
	s.Gate.Enabled = true
	s.Master = dsp.Master{DC: true, Bass: 2, Middle: -2, Treble: 1}
	for i := range s.Blocks {
		eq := dsp.DefaultEQ()
		for j := range eq.Bands {
			eq.Bands[j].Enabled = true
			eq.Bands[j].DB = 1
		}
		s.Blocks[i].EQ = eq
	}
}

func TestRigEffectsBudget(t *testing.T) {
	measureRoute(t, "FX", effectsRig(t), false)
	measureRoute(t, "FX bypass", effectsRig(t), true)
}
func BenchmarkSwitch(b *testing.B) {
	for _, n := range []int{64, 128, 256, 512} {
		b.Run(strconv.Itoa(n), func(b *testing.B) {
			m := effectsRig(b)
			r, err := newRoute(2, 0, n, m)
			if err != nil {
				b.Fatal(err)
			}
			in := bytes.Repeat(pcm(.1, 0), n)
			out := make([]byte, len(in))
			m.SetMuted(false)
			b.ReportAllocs()
			for b.Loop() {
				m.SetBypass(!m.Bypassed())
				r.data(out, in, uint32(n))
			}
			if r.halted() {
				b.Fatal("fault")
			}
		})
	}
}

func delayedRig(t *testing.T, taps int) dsp.Rig {
	s := testRig(t, taps, 0)
	path := s.Blocks[1].File
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(data[len(data)-4:], math.Float32bits(1))
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestRigIrregularBlocks(t *testing.T) {
	// The first three blocks end exactly at the FIR wrap. Later blocks
	// cross it with nonzero history, and the last block is short.
	const taps = 1 + 17 + 128
	s := delayedRig(t, taps)
	enableEffects(&s)
	input := make([]float32, 4096+13)
	for i := range input {
		if i < 3000 {
			input[i] = float32(.25 * math.Sin(2*math.Pi*440*float64(i)/48000))
		}
	}
	run := func(sizes ...int) []float32 {
		m := prepared(t, s)
		m.SetMuted(false)
		var out []float32
		for b, start := 0, 0; start < len(input); b++ {
			end := min(start+sizes[b%len(sizes)], len(input))
			block := make([]float32, end-start)
			for i := range block {
				block[i] = float32(math.NaN())
			}
			if !m.Process(block, input[start:end]) {
				t.Fatalf("process at %d", start)
			}
			out = append(out, block...)
			start = end
		}
		if len(out) != len(input) {
			t.Fatalf("got %d samples, want %d", len(out), len(input))
		}
		return out
	}
	whole, split := run(len(input)), run(1, 17, 128, 512)
	var peak, maxErr float64
	var worst int
	for i, v := range whole {
		diff := math.Abs(float64(v) - float64(split[i]))
		if math.IsNaN(diff) || math.IsInf(diff, 0) {
			t.Fatalf("non-finite at %d: %g vs %g", i, v, split[i])
		}
		peak = max(peak, math.Abs(float64(v)))
		if diff > maxErr {
			maxErr, worst = diff, i
		}
	}
	// Fixed settings preserve the order of all per-sample operations.
	if peak == 0 || maxErr != 0 {
		t.Fatalf("peak %g, max error %g at %d", peak, maxErr, worst)
	}
	t.Logf("%d samples, max error %g", len(split), maxErr)
}

func TestRigBypassDoesNotReplayDelayedAudio(t *testing.T) {
	s := delayedRig(t, 2)
	s.Blocks = s.Blocks[1:]
	m := prepared(t, s)
	m.SetMuted(false)
	sample := func(input, want float32) {
		t.Helper()
		x := [1]float32{input}
		if !m.Process(x[:], x[:]) || x[0] != want {
			t.Fatalf("got %v, want %v", x[0], want)
		}
	}
	sample(.5, 0)
	edit := m.Settings()
	edit.Blocks[0].Bypass = true
	if err := m.UpdateEffects(edit); err != nil {
		t.Fatal(err)
	}
	sample(.25, .25)
	m.SetMuted(true)
	sample(0, 0)
	edit.Blocks[0].Bypass = false
	if err := m.UpdateEffects(edit); err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	sample(0, 0)
}

func TestRigBlockBypassAllocs(t *testing.T) {
	m := effectsRig(t)
	m.SetMuted(false)
	var x [128]float32
	x[0] = .5
	if !m.Process(x[:], x[:]) {
		t.Fatal("initial fault")
	}
	edit := m.Settings()
	for i := range 2 {
		edit.Blocks[i].Bypass = true
	}
	edit.Gate.Enabled = false
	edit.Master = dsp.Master{}
	if err := m.UpdateEffects(edit); err != nil {
		t.Fatal(err)
	}
	if got := testing.AllocsPerRun(100, func() {
		x[0] = .25
		if !m.Process(x[:], x[:]) {
			t.Fatal("bypass fault")
		}
	}); got != 0 || x[0] != .25 {
		t.Fatal(got, x[0])
	}
}
