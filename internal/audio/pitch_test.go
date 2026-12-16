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

func TestPitchMute(t *testing.T) {
	spec := mergeRig(t)
	spec.Pitch = dsp.Pitch{Semitones: 12, Mix: 1}
	m := prepared(t, spec)
	m.SetMuted(false)
	l, r := make([]float32, 8192), make([]float32, 8192)
	l[0] = 1
	if ok, _ := m.ProcessStereoGeneration(l[:1], r[:1], l[:1], m.Generation()); !ok {
		t.Fatal("input")
	}
	m.SetMuted(true)
	if ok, _ := m.ProcessStereoGeneration(l[:1], r[:1], l[:1], m.Generation()); !ok {
		t.Fatal("mute")
	}
	m.SetMuted(false)
	if ok, _ := m.ProcessStereoGeneration(l, r, l, m.Generation()); !ok {
		t.Fatal("resume")
	}
	for i := range l {
		if l[i] != 0 || r[i] != 0 {
			t.Fatal("stale grain", i)
		}
	}
}
