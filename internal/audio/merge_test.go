package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"slices"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func mergeRig(t testing.TB) dsp.Rig {
	t.Helper()
	left := testRig(t, 1, 1).Blocks[1]
	right := testRig(t, 1, -.5).Blocks[1]
	left.ID, left.Branch = "l", "left"
	right.ID, right.Branch = "r", "right"
	return dsp.Rig{Blocks: []dsp.Block{left, right}}
}

func postIR(t testing.TB, id string, gains ...float32) dsp.Block {
	t.Helper()
	b := testIRRig(t, 1, gains).Blocks[1]
	b.ID, b.Branch = id, "post"
	return b
}

func postNAM(t testing.TB) dsp.Block {
	t.Helper()
	path := t.TempDir() + "/double.nam"
	if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
		t.Fatal(err)
	}
	return dsp.Block{ID: "mono", Kind: "nam", Branch: "post", File: path, Mix: 1}
}

func TestMerge(t *testing.T) {
	// L=.5, R=-.25. Mono IR scales both; stereo IR applies its own column.
	rig := mergeRig(t)
	rig.Blocks = append(rig.Blocks, postIR(t, "mono-ir", .5), postIR(t, "stereo-ir", 2, -1))
	check := func(l, r float32) {
		t.Helper()
		m := prepared(t, rig)
		route, err := newRoute(2, 0, 128, m)
		if err != nil {
			t.Fatal(err)
		}
		in := bytes.Repeat(pcm(.5, 1), 128)
		out := make([]byte, len(in))
		m.SetMuted(false)
		if n := testing.AllocsPerRun(20, func() { route.data(out, in, 128) }); n != 0 || route.halted() {
			t.Fatal(n)
		}
		if !bytes.Equal(out, bytes.Repeat(pcm(l, r), 128)) {
			t.Fatal(out[:8], l, r)
		}
	}
	check(.5, .125)
	rig.Blocks = append(rig.Blocks, postNAM(t))
	check(.625, .625)
	rig.Blocks[4].Mix = .5
	check(.5625, .375)
	rig.Blocks[4].Mix = 0
	check(.5, .125)
	rig.Blocks[4].Bypass = true
	check(.5, .125)
}

func delayedIR(t *testing.T, branch string, gain float32) dsp.Block {
	t.Helper()
	b := testRig(t, 514, 0).Blocks[1]
	b.Branch = branch
	data, err := os.ReadFile(b.File)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(data[len(data)-4:], math.Float32bits(gain))
	if err := os.WriteFile(b.File, data, 0600); err != nil {
		t.Fatal(err)
	}
	return b
}

func TestMergeProbeRightTail(t *testing.T) {
	// Only R can overflow. Its last tap arrives at 513 + 513, beyond
	// the probe window if either the right or shared delay is omitted.
	rig := mergeRig(t)
	right := delayedIR(t, "right", 1)
	right.ID = "r"
	rig.Blocks[1] = right
	post := delayedIR(t, "post", math.MaxFloat32)
	rig.Blocks = append(rig.Blocks, post)
	for _, boost := range []int{0, 12} {
		rig.Blocks[1].InDB, rig.Blocks[1].OutDB = boost, boost
		m := prepared(t, rig)
		m.SetMuted(false)
		if m.ProbeRig() != (boost == 0) {
			t.Fatalf("unexpected probe result with %d dB on right input and output", boost)
		}
	}
}

func TestMergeTail(t *testing.T) {
	// The last mono tap must delay the two branches independently.
	rig := mergeRig(t)
	b := delayedIR(t, "post", 1)
	rig.Blocks = append(rig.Blocks, b, postIR(t, "pair", .5, -1))
	for _, n := range []int{1, 17, 64, 128, 256, 512, 1025} {
		m := prepared(t, rig)
		m.SetMuted(false)
		l, r := make([]float32, 1025), make([]float32, 1025)
		l[0] = .5
		for i := 0; i < len(l); i += n {
			end := min(i+n, len(l))
			if ok, muted := m.ProcessStereoGeneration(l[i:end], r[i:end], l[i:end], m.Generation()); !ok || muted {
				t.Fatal(i, n)
			}
		}
		if l[513] != .25 || r[513] != .25 {
			t.Fatal(n, l[513], r[513])
		}
		l[513], r[513] = 0, 0
		if slices.ContainsFunc(l, nonzero) || slices.ContainsFunc(r, nonzero) {
			t.Fatal("tail leakage", n)
		}
	}
	m := prepared(t, rig)
	m.SetMuted(false)
	l, r := []float32{.5}, []float32{0}
	if ok, _ := m.ProcessStereoGeneration(l, r, l, m.Generation()); !ok {
		t.Fatal("impulse")
	}
	edit := m.Settings()
	for _, bypass := range []bool{true, false} {
		edit.Blocks[2].Bypass = bypass
		if err := m.UpdateEffects(edit); err != nil {
			t.Fatal(err)
		}
		l, r = make([]float32, 512), make([]float32, 512)
		if ok, _ := m.ProcessStereoGeneration(l, r, l, m.Generation()); !ok || slices.ContainsFunc(l, nonzero) || slices.ContainsFunc(r, nonzero) {
			t.Fatal("bypass tail", bypass)
		}
	}
}

func TestMergeFault(t *testing.T) {
	rig := mergeRig(t)
	rig.Blocks = append(rig.Blocks, postIR(t, "fault", 1, math.MaxFloat32), postNAM(t))
	m := prepared(t, rig)
	m.SetMuted(false)
	for _, v := range []float32{8, .1} {
		left, right := []float32{.1, v}, []float32{1, 1}
		if ok, _ := m.ProcessStereoGeneration(left, right, left, m.Generation()); ok || slices.ContainsFunc(left, nonzero) || slices.ContainsFunc(right, nonzero) {
			t.Fatal("unlatched fault", left, right)
		}
	}
}

func TestMergeEQ(t *testing.T) {
	for _, position := range []string{"pre", "post"} {
		rig := mergeRig(t)
		tail := postIR(t, "eq", .25)
		tail.EQ = dsp.DefaultEQ()
		tail.EQ.Position = position
		tail.EQ.Bands[1].Enabled = true
		tail.EQ.Bands[1].DB = 4
		tail.Mix = .5
		rig.Blocks = append(rig.Blocks, tail)
		m := prepared(t, rig)
		m.SetMuted(false)
		l, r := make([]float32, 1025), make([]float32, 1025)
		l[0] = .5
		if ok, _ := m.ProcessStereoGeneration(l, r, l, m.Generation()); !ok || l[1] == 0 {
			t.Fatal(position)
		}
		for i := range l {
			if r[i] != -.5*l[i] {
				t.Fatal(position, i, l[i], r[i])
			}
		}
	}
}
