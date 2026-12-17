package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// Interleave the paths and put R first to catch accidental serial processing.
func splitRig(t testing.TB) dsp.Rig {
	t.Helper()
	l, r := testRig(t, 256, .75).Blocks, testRig(t, 256, -.5).Blocks
	pre := l[0]
	pre.ID = "shared"
	for i := range l {
		l[i].ID, l[i].Branch = "l-"+l[i].ID, "left"
		r[i].ID, r[i].Branch = "r-"+r[i].ID, "right"
	}
	return dsp.Rig{Blocks: []dsp.Block{pre, r[0], l[0], r[1], l[1]}}
}

func TestSplitRig(t *testing.T) {
	spec := splitRig(t)
	enableEffects(&spec)
	spec.Blocks[2].InDB = -6
	spec.Blocks[3].Mix = .75
	m := prepared(t, spec)
	if m.HasStereoIR() || !m.Muted() {
		t.Fatal("split topology or startup mute")
	}
	serial := func(side string) *dsp.Mono {
		ref := spec
		ref.Blocks = nil
		for _, b := range spec.Blocks {
			if b.Branch == "" || b.Branch == side {
				b.Branch = ""
				ref.Blocks = append(ref.Blocks, b)
			}
		}
		return prepared(t, ref)
	}
	l, r := serial("left"), serial("right")
	distinct := false
	for j, n := range []int{1, 17, 64, 128, 256, 512, 65, 1025, 512, 128} {
		in := make([]float32, n)
		for i := range in {
			in[i] = float32(.25 * math.Sin(float64(i+1)))
		}
		for _, p := range []*dsp.Mono{m, l, r} {
			p.SetMuted(j == 0 || j == 6)
			p.SetBypass(j == 3 || j == 4)
			if j == 2 {
				p.SetGainTarget(-3, -6)
			}
			if j == 7 || j == 8 {
				p.ToggleTuner()
			}
		}
		if j == 2 || j == 5 {
			for _, p := range []*dsp.Mono{m, r} {
				edit := p.Settings()
				edit.Blocks[1].Bypass = j == 2
				if err := p.UpdateEffects(edit); err != nil {
					t.Fatal(err)
				}
			}
		}
		left, right, want := make([]float32, n), make([]float32, n), make([]float32, n)
		if ok, muted := m.ProcessStereoGeneration(left, right, in, m.Generation()); !ok || muted != m.Muted() {
			t.Fatal(j)
		}
		if !l.Process(want, in) || !slices.Equal(want, left) {
			t.Fatal("left", j)
		}
		if !r.Process(want, in) || !slices.Equal(want, right) {
			t.Fatal("right", j)
		}
		distinct = distinct || !slices.Equal(left, right)
	}
	if !distinct {
		t.Fatal("identical channels")
	}
}

func TestSplitRoute(t *testing.T) {
	rig := splitRig(t)
	path := t.TempDir() + "/double.nam"
	if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
		t.Fatal(err)
	}
	for i := range 3 {
		rig.Blocks[i].File = path
	}
	rig.Blocks[1].Bypass = true
	m := prepared(t, rig)
	route, err := newRoute(2, 0, 128, m)
	if err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	in, out := bytes.Repeat(pcm(.125, 1), 128), make([]byte, 128*8)
	if n := testing.AllocsPerRun(100, func() { route.data(out, in, 128) }); n != 0 || route.halted() {
		t.Fatal(n)
	}
	if !bytes.Equal(out, bytes.Repeat(pcm(.375, -.125), 128)) || m.TakePeaks() != (dsp.Peaks{Input: .125, Output: .375}) {
		t.Fatal("branch output")
	}
	next := prepared(t, rig)
	poll := route.startFade(t.Context(), m, next)
	if poll == nil {
		t.Fatal("fade")
	}
	route.pending.Load().deadline = time.Second
	for range 8 {
		route.data(out, in, 128)
	}
	if done, ok := poll(); !done || !ok || !bytes.Equal(out, bytes.Repeat(pcm(.375, -.125), 128)) {
		t.Fatal("fade output")
	}
	// Overload just the right amp at the end of the block.
	edit := next.Settings()
	edit.Blocks[1].Bypass = false
	edit.Blocks[2].Bypass = true
	if err := next.UpdateEffects(edit); err != nil {
		t.Fatal(err)
	}
	binary.NativeEndian.PutUint32(in[len(in)-8:], math.Float32bits(math.MaxFloat32/3))
	route.data(out, in, 128)
	if route.fault.Load() != faultInference || !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("one-sided failure")
	}
}

func TestSplitBudget(t *testing.T) {
	measureRoute(t, "shared NAM + 2x(NAM + cab256)", prepared(t, splitRig(t)), false)
}

func TestSplitRejectsStereoCab(t *testing.T) {
	rig := splitRig(t)
	rig.Blocks[4].File = stereoRig(t, 1, -1).Blocks[0].File
	rig.Blocks[4].Bypass = true
	if _, err := rig.Prepare(); err == nil {
		t.Fatal("stereo branch cab accepted")
	}
}
