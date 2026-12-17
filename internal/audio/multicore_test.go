package audio

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// Offline only: a channel rendezvous on every block is not safe in the
// audio callback. Include both handoffs and the final mix in the timing.
func (o *overlap) parallelRunner(t testing.TB, n int) func() bool {
	start := make(chan struct{})
	done := make(chan bool)
	go func() {
		defer close(done)
		for range start {
			ok, muted := o.b.process(o.temp, o.in, uint32(n))
			done <- ok && !muted
		}
	}()
	t.Cleanup(func() {
		close(start)
		<-done
	})
	return func() bool {
		start <- struct{}{}
		ok, muted := o.a.process(o.out, o.in, uint32(n))
		// Join even on failure. Only mix (and swap routes) after both finish.
		if !<-done || !ok || muted {
			clear(o.out)
			return false
		}
		o.mix(n * 8)
		return true
	}
}

func multicoreFixture(t testing.TB, spec dsp.Rig, n int, doubled bool) *overlap {
	load := func() *dsp.Mono {
		if !doubled {
			return prepared(t, spec)
		}
		m, err := spec.Prepare2x()
		if err != nil {
			t.Fatal(err)
		}
		if m.OversampleDelay() == 0 {
			t.Fatal("missing 2x path")
		}
		return m
	}
	a, b := load(), load()
	b.SetGains(-3, -6)
	return overlapFixture(t, a, b, n)
}

var multicoreCases = []overlapCase{
	{name: "FX", taps: 256},
	{name: "Wave8", width: 8, taps: 256},
	{name: "TwoWave8", width: 8, twoNAM: true, taps: 256},
}

func TestMulticoreOverlap(t *testing.T) {
	cases := append(multicoreCases, overlapCase{name: "Stereo", stereo: true, taps: 256})
	for _, tc := range cases {
		spec := tc.rig(t)
		sizes := []int{128}
		if tc.stereo {
			sizes = []int{37, 64, 128, 256, 512}
		}
		for _, n := range sizes {
			for _, doubled := range []bool{false, true} {
				t.Run(fmt.Sprintf("%s/%d/2x=%t", tc.name, n, doubled), func(t *testing.T) {
					ref := multicoreFixture(t, spec, n, doubled)
					o := multicoreFixture(t, spec, n, doubled)
					run := o.parallelRunner(t, n)
					silence := make([]byte, len(o.out))
					distinct := false
					// Both runners share mix. Check direction and position independently.
					first, second := o.a, o.b
					blocks := (overlapSamples + n - 1) / n
					for i := range 2*blocks + 1 {
						if !ref.process(n) || !run() || !bytes.Equal(ref.out, o.out) || !bytes.Equal(ref.temp, o.temp) {
							t.Fatalf("block %d: fault, mute or PCM mismatch", i)
						}
						if (i+1)%blocks == 0 {
							first, second = second, first
						}
						if o.a != first || o.b != second || o.pos != ((i+1)%blocks)*n {
							t.Fatalf("block %d: unexpected fade direction or position %d", i, o.pos)
						}
						if !bytes.Equal(o.out, silence) && !bytes.Equal(o.temp, silence) && !bytes.Equal(o.out, o.temp) {
							distinct = true
						}
					}
					if !distinct {
						t.Fatal("silent or identical outputs")
					}
				})
			}
		}
	}
}

func TestMulticoreMute(t *testing.T) {
	const n = 128
	spec := overlapCase{taps: 256}.rig(t)
	for _, worker := range []bool{false, true} {
		o := multicoreFixture(t, spec, n, false)
		run := o.parallelRunner(t, n)
		if !run() {
			t.Fatal("warmup")
		}
		target := o.a
		if worker {
			target = o.b
		}
		target.active.Load().SetMuted(true)
		if run() || !bytes.Equal(o.out, make([]byte, len(o.out))) {
			t.Fatalf("mute leaked audio, worker=%t", worker)
		}
	}
}

func BenchmarkMulticoreOverlap(b *testing.B) {
	const n = 128
	for _, tc := range multicoreCases {
		spec := tc.rig(b)
		for _, factor := range []int{1, 2} {
			for _, mode := range []string{"serial", "parallel"} {
				b.Run(fmt.Sprintf("%s/%dx/%s", tc.name, factor, mode), func(b *testing.B) {
					o := multicoreFixture(b, spec, n, factor == 2)
					run := func() bool { return o.process(n) }
					if mode == "parallel" {
						run = o.parallelRunner(b, n)
					}
					reportOverlap(b, n, measureBlocks(b, run))
				})
			}
		}
	}
}
