package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// Overlay only. Compare the same synthetic weights, EQ and base-rate cabs.
func probeRig(t testing.TB, name string) dsp.Rig {
	if name == "split" {
		r := splitRig(t)
		extra := r.Blocks[2]
		extra.ID = "second-left"
		r.Blocks = slices.Insert(r.Blocks, 3, extra)
		enableEffects(&r)
		return r
	}
	c := overlapCase{taps: 256, twoNAM: true}
	if name == "wave8" {
		c.width = 8
	}
	return c.rig(t)
}

func probeRoute(t testing.TB, s dsp.Rig, n int, mode string) func() {
	a := dsp.PrepareNAMProbe(t, s, mode == "2x" || mode == "2dual", mode == "1to2")
	var next *dsp.Mono
	if mode == "1to2" || mode == "2dual" || mode == "1dual" {
		next = dsp.PrepareNAMProbe(t, s, mode != "1dual", false)
		next.SetGains(-3, -6)
	}
	run, _ := preparedProbe(t, a, next, n)
	return run
}

func preparedProbe(t testing.TB, a, next *dsp.Mono, n int) (func(), []byte) {
	r, err := newRoute(2, 0, n, a)
	if err != nil {
		t.Fatal(err)
	}
	a.SetMuted(false)
	var change *transition
	if next != nil {
		next.SetMuted(false)
		change = r.candidate(next)
		// Record all misses instead of muting on the first one.
		change.deadline = time.Hour
		r.pending.Store(change)
	}
	x := make([]float32, 2*n)
	for i := range n {
		x[2*i] = float32(.25 * math.Sin(2*math.Pi*float64(i)/64))
	}
	in, out := pcm(x...), make([]byte, 8*n)
	run := func() {
		if change != nil {
			change.pos = 0
		}
		if ok, mute := r.process(out, in, uint32(n)); !ok || mute {
			t.Fatal("probe failed")
		}
	}
	// Validate the warmed fixture outside the measured interval. A silent
	// route can return success, as can a fade that already retired one Rig.
	for range 32 {
		run()
	}
	live := func(x []float32) bool {
		return slices.ContainsFunc(x, func(v float32) bool { return v != 0 })
	}
	if !live(r.scratch) || !live(r.right) {
		t.Fatal("silent output channel")
	}
	if change != nil && (r.pending.Load() != change || change.pos != n || !live(change.work) || !live(change.right)) {
		t.Fatal("expected active two-channel overlap")
	}
	return run, out
}

func TestNAMBudgetRoutes(t *testing.T) {
	for _, name := range []string{"serial", "split", "wave8"} {
		s := probeRig(t, name)
		for _, mode := range []string{"1x", "2x", "1dual", "1to2", "2dual"} {
			t.Run(name+"/"+mode, func(t *testing.T) {
				run := probeRoute(t, s, 128, mode)
				if got := testing.AllocsPerRun(10, run); got != 0 {
					t.Fatal(got)
				}
			})
		}
	}
}

func BenchmarkNAMBudget(b *testing.B) {
	for _, name := range []string{"serial", "split", "wave8"} {
		s := probeRig(b, name)
		for _, n := range []int{64, 128, 256, 512} {
			for _, mode := range []string{"1x", "2x", "1dual", "1to2", "2dual"} {
				b.Run(fmt.Sprintf("%s/%d/%s", name, n, mode), func(b *testing.B) {
					run := probeRoute(b, s, n, mode)
					benchmarkProbe(b, n, run)
				})
			}
		}
	}
}

func benchmarkProbe(b *testing.B, n int, run func()) {
	times := make([]time.Duration, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range times {
		start := time.Now()
		run()
		times[i] = time.Since(start)
	}
	b.StopTimer()
	period := time.Second * time.Duration(n) / 48000
	p, peak, over := overlapStats(times, period)
	b.ReportMetric(float64(p), "ns/p99")
	b.ReportMetric(float64(peak), "ns/max")
	b.ReportMetric(float64(over), "overruns")
	b.ReportMetric(100*float64(p)/float64(period), "pct-period/p99")
}

// Two stages add 96 frames, half a 250 Hz period. Use a continuous tone
// across the handoff and compare every output sample against delayed dry.
func TestNAMBudgetFade(t *testing.T) {
	path := t.TempDir() + "/identity.nam"
	data := []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	spec := dsp.Rig{Blocks: []dsp.Block{{ID: "a", Kind: "nam", File: path, Mix: 1}, {ID: "b", Kind: "nam", File: path, Mix: 1}}}
	const n = 128
	for _, tc := range []struct {
		padded  bool
		history int
	}{{false, 192}, {true, 0}, {true, 192}} {
		padded := tc.padded
		old := dsp.PrepareNAMProbe(t, spec, false, padded)
		next := dsp.PrepareNAMProbe(t, spec, true, false)
		r, err := newRoute(1, 0, n, old)
		if err != nil {
			t.Fatal(err)
		}
		old.SetMuted(false)
		var poll func() (bool, bool)
		in, out := make([]byte, n*4), make([]byte, n*8)
		tone := func(i int) float32 { return float32(.5 * math.Cos(2*math.Pi*float64(i)/192)) }
		var worst, midpoint float64
		for block := -3; block < 12; block++ {
			if block == 0 {
				poll = r.startFade(t.Context(), old, next)
				if poll == nil {
					t.Fatal("start")
				}
				tr := r.pending.Load()
				tr.deadline = time.Hour
				// Two pairs of FIRs have support through sample 192. Let the
				// candidate process that history before contributing to the mix.
				tr.pos = -tc.history
			}
			for i := range n {
				binary.NativeEndian.PutUint32(in[4*i:], math.Float32bits(tone(block*n+i)))
			}
			if ok, mute := r.process(out, in, n); !ok || mute {
				t.Fatal("route")
			}
			if block < 0 {
				continue
			}
			for i := range n {
				l := binary.NativeEndian.Uint32(out[8*i:])
				if l != binary.NativeEndian.Uint32(out[8*i+4:]) {
					t.Fatal("stereo")
				}
				sample := math.Float32frombits(l)
				if block*n+i == tc.history+overlapSamples/2-1 {
					midpoint = math.Abs(float64(sample))
				}
				worst = max(worst, math.Abs(float64(sample-tone(block*n+i-96))))
			}
			done, applied := poll()
			if done != ((block+1)*n >= tc.history+overlapSamples) || done != applied {
				t.Fatal("ack", block)
			}
		}
		t.Logf("padded=%t history=%d midpoint=%g max error=%g", padded, tc.history, midpoint, worst)
		switch {
		case !padded:
			if !(midpoint < 1e-4) {
				t.Fatal("expected cancellation without delay")
			}
		case tc.history == 0:
			if !(worst > .01) {
				t.Fatal("expected startup dip without warmup")
			}
		default:
			if !(worst < 1e-4 && midpoint > .49) {
				t.Fatal("fade alignment")
			}
		}
	}
}
