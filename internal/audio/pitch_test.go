package audio

import (
	"fmt"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func BenchmarkPitch(b *testing.B) {
	spec := testRig(b, 256, .5)
	for _, semi := range []int{0, 24} {
		spec.Pitch = dsp.Pitch{Semitones: semi, Mix: 1}
		for _, n := range []int{64, 128, 256, 512} {
			for _, dual := range []bool{false, true} {
				b.Run(fmt.Sprintf("%d/%d/dual=%t", semi, n, dual), func(b *testing.B) { benchmarkOverlap(b, spec, n, dual) })
			}
		}
	}
}
