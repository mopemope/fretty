package audio

import (
	"fmt"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func highRoute(t testing.TB, spec dsp.Rig, n, factor int, dual bool) func() {
	a := dsp.PrepareHighProbe(t, spec, factor)
	var next *dsp.Mono
	if dual {
		next = dsp.PrepareHighProbe(t, spec, factor)
		next.SetGains(-3, -6)
	}
	run, _ := preparedProbe(t, a, next, n)
	return run
}

func BenchmarkHighNAM(b *testing.B) {
	for _, tc := range []overlapCase{
		{name: "FX", taps: 256},
		{name: "Wave8", width: 8, taps: 256},
		{name: "TwoWave8", width: 8, taps: 256, twoNAM: true},
	} {
		spec := tc.rig(b)
		for _, n := range []int{128, 256, 64, 512} {
			for _, f := range []int{2, 4, 8} {
				for _, dual := range []bool{false, true} {
					b.Run(fmt.Sprintf("%s/%d/%dx/dual=%t", tc.name, n, f, dual), func(b *testing.B) {
						benchmarkProbe(b, n, highRoute(b, spec, n, f, dual))
					})
				}
			}
		}
	}
}

func TestHighNAMRoutes(t *testing.T) {
	spec := overlapCase{taps: 256, twoNAM: true}.rig(t)
	for _, f := range []int{4, 8} {
		for _, n := range []int{64, 128, 256, 512} {
			for _, dual := range []bool{false, true} {
				run := highRoute(t, spec, n, f, dual)
				if got := testing.AllocsPerRun(10, run); got != 0 {
					t.Fatalf("%dx n=%d dual=%t allocs=%g", f, n, dual, got)
				}
			}
		}
	}
}
