package dsp

import (
	"math"
	"slices"
	"testing"
)

// At either LFO extreme, moving one tap by 62% sweeps nearly one
// sample per frame. A 1 kHz tone can stall or double in frequency.
func TestChorusDepthRecall(t *testing.T) {
	for _, at := range []int{10000, 30000} {
		for j := range 12 {
			m := fxProcessor(t, FX{Chorus: Chorus{Enabled: true, Depth: 18, Rate: 1.2, Mix: .18}})
			x := make([]float32, at+fadeSamples)
			for i := range x {
				x[i] = .5 * float32(math.Sin(math.Pi*(float64(i)/24+float64(j)/6)))
			}
			if !m.Process(x[:at], x[:at]) {
				t.Fatal("startup")
			}
			e := m.Settings()
			e.FX.Chorus = Chorus{Enabled: true, Depth: 80, Rate: 2, Mix: .5}
			if err := m.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
			if !m.Process(x[at:], x[at:]) {
				t.Fatal("recall")
			}
			var mean, c, s float64
			for i, v := range x[at:] {
				sn, cs := math.Sincos(math.Pi * float64(i) / 12)
				mean += float64(v)
				c += float64(v) * cs
				s += float64(v) * sn
			}
			// Both unwanted projections stay under 6% of the input amplitude.
			if math.Max(math.Abs(mean), 2*math.Hypot(c, s))/fadeSamples > .03 {
				t.Fatalf("tap swept through the signal at %d phase %d", at, j)
			}
		}
	}
}

func TestChorusDepthQueuedEdit(t *testing.T) {
	render := func(block int) []float32 {
		var s chorusState
		buf := make([]float32, 1024)
		x := tone(4300)
		h := Chorus{Enabled: true, Depth: 5, Rate: 1, Mix: .6, Width: 65}
		at := 0
		for _, edit := range []struct{ end, depth int }{{2000, 5}, {2060, 100}, {2077, 10}, {len(x), 57}} {
			h.Depth = edit.depth
			for part := range slices.Chunk(x[at:edit.end], block) {
				s.process(part, buf, h, at > 0, true)
			}
			at = edit.end
		}
		if s.depthFade != 0 || s.depth != float64(h.Depth)*.01*chorusExcursion {
			t.Fatal("latest depth did not settle")
		}
		return x
	}
	ref := render(4300)
	for _, n := range []int{1, 19, 128, 512} {
		if !slices.Equal(ref, render(n)) {
			t.Fatal("depth edit depends on block", n)
		}
	}
}
