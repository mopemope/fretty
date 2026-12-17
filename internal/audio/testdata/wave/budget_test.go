package audio

import (
	"bytes"
	"fmt"
	"testing"

	probe "github.com/mopemope/fretty.go/internal/audio/testdata/wave/probe"
	"github.com/mopemope/fretty.go/internal/dsp"
)

type waveMode struct {
	name          string
	doubled, dual bool
}

var waveModes = []waveMode{
	{name: "1x"},
	{name: "1dual", dual: true},
	{name: "2x", doubled: true},
	{name: "2dual", doubled: true, dual: true},
}

func (mode waveMode) pair(t testing.TB, s dsp.Rig, vector bool) (*dsp.Mono, *dsp.Mono) {
	t.Helper()
	build := func() *dsp.Mono {
		m := dsp.PrepareNAMProbe(t, s, mode.doubled, false)
		if vector {
			if s.Blocks[0].File != s.Blocks[1].File {
				t.Fatal("expected identical weights")
			}
			data, _, err := s.Blocks[0].ReadAsset()
			if err != nil {
				t.Fatal(err)
			}
			dsp.InstallWaveProbe(t, m, func() *probe.Model { return vectorModel(t, data) })
		}
		if mode.doubled && m.OversampleDelay() != 96 || !mode.doubled && m.OversampleDelay() != 0 {
			t.Fatal("unexpected latency")
		}
		return m
	}
	a := build()
	if !mode.dual {
		return a, nil
	}
	next := build()
	next.SetGains(-3, -6)
	return a, next
}

func waveRig(t testing.TB, width int) dsp.Rig {
	return overlapCase{width: width, taps: 256, twoNAM: true}.rig(t)
}

func TestWaveRoutes(t *testing.T) {
	for _, width := range []int{8, 16} {
		s := waveRig(t, width)
		for _, mode := range waveModes {
			a, b := mode.pair(t, s, false)
			c, d := mode.pair(t, s, true)
			run, want := preparedProbe(t, a, b, 128)
			simd, got := preparedProbe(t, c, d, 128)
			for range 16 {
				run()
				simd()
				if !bytes.Equal(got, want) {
					t.Fatalf("PCM mismatch Wave%d/%s", width, mode.name)
				}
			}
			if allocs := testing.AllocsPerRun(10, simd); allocs != 0 {
				t.Fatal(allocs)
			}
		}
	}
}

func BenchmarkWaveBudget(b *testing.B) {
	for _, width := range []int{8, 16} {
		s := waveRig(b, width)
		for _, n := range []int{64, 128, 256, 512} {
			for _, mode := range waveModes {
				for _, vector := range []bool{false, true} {
					name := fmt.Sprintf("Wave%d/%d/%s/simd=%t", width, n, mode.name, vector)
					b.Run(name, func(b *testing.B) {
						a, next := mode.pair(b, s, vector)
						run, _ := preparedProbe(b, a, next, n)
						benchmarkProbe(b, n, run)
					})
				}
			}
		}
	}
}

// Run separately from timing benchmarks. Unlike preparedProbe, this keeps
// the production warmup, deadline, three trials and early rejection.
func TestWaveAdmission(t *testing.T) {
	for _, width := range []int{8, 16} {
		s := waveRig(t, width)
		for _, mode := range waveModes {
			if !mode.doubled && !mode.dual { // 1x playback has no admission gate.
				continue
			}
			for _, vector := range []bool{false, true} {
				a, next := mode.pair(t, s, vector)
				r, err := newRoute(2, 0, 128, a)
				if err != nil {
					t.Fatal(err)
				}
				pass, err := r.measureBudget(t.Context(), next, r.halted)
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("Wave%d/%s simd=%t admitted=%t", width, mode.name, vector, pass)
			}
		}
	}
}
