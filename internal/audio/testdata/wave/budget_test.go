package audio

import (
	"bytes"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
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
		if m.NAMBackend() != "WaveNet AVX2" {
			t.Fatalf("expected WaveNet AVX2, got %q", m.NAMBackend())
		}
		if !vector {
			if s.Blocks[0].File != s.Blocks[1].File {
				t.Fatal("expected identical weights")
			}
			data, _, err := s.Blocks[0].ReadAsset()
			if err != nil {
				t.Fatal(err)
			}
			dsp.InstallWaveProbe(t, m, func() *nam.Model { return waveModel(t, data) })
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

// The throughput benchmark rewinds the fade on every callback. Also compare
// an uninterrupted transition through acknowledgement and the next block.
func TestWaveHandoff(t *testing.T) {
	const n = 128
	input := make([]float32, 2*n)
	for i := range n {
		input[2*i] = float32(.25 * math.Sin(2*math.Pi*float64(i)/64))
	}
	in := pcm(input...)
	for _, width := range []int{8, 16} {
		s := waveRig(t, width)
		for _, mode := range waveModes {
			if !mode.dual {
				continue
			}
			render := func(vector bool) []byte {
				old, next := mode.pair(t, s, vector)
				r, err := newRoute(2, 0, n, old)
				if err != nil {
					t.Fatal(err)
				}
				old.SetMuted(false)
				end := (next.WarmupSamples() + overlapSamples + n - 1) / n
				out := make([]byte, (end+1)*8*n)
				process := func(dst []byte) {
					if ok, muted := r.process(dst, in, n); !ok || muted {
						t.Fatal("handoff failed")
					}
				}
				for range 16 {
					process(out[:8*n])
				}
				poll := r.startFade(t.Context(), old, next)
				if poll == nil {
					t.Fatal("start fade")
				}
				// Check PCM independently of host load, including under -race.
				r.pending.Load().deadline = time.Hour
				for i := range end + 1 {
					process(out[i*8*n : (i+1)*8*n])
					done, applied := poll()
					if done != (i+1 >= end) || applied != done {
						t.Fatalf("Wave%d/%s vector=%t block=%d done=%t applied=%t", width, mode.name, vector, i, done, applied)
					}
				}
				return out
			}
			if !bytes.Equal(render(false), render(true)) {
				t.Fatalf("handoff PCM mismatch Wave%d/%s", width, mode.name)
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
				name := fmt.Sprintf("Wave%d/%s/simd=%t", width, mode.name, vector)
				t.Run(name, func(t *testing.T) {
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
				})
			}
		}
	}
}
