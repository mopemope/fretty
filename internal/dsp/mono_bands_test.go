package dsp

import (
	"math"
	"testing"
)

func TestMonoBands(t *testing.T) {
	var silence MonoMeter
	if silence.Finish().Deepest() != -1 {
		t.Fatal("silent reference")
	}
	for _, n := range []int{1, 1024, 2048, 2049, 48013} {
		for _, r := range []float32{-1, 0, 1} {
			lft, rgt := make([]float32, n), make([]float32, n)
			lft[n-1], rgt[n-1] = 1, r
			var m MonoMeter
			for i := 0; i < n; i += 17 {
				end := min(i+17, n)
				m.Add(lft[i:end], rgt[i:end])
			}
			for _, b := range m.Finish() {
				if b.DB == nil {
					t.Fatal("lost last sample", n)
				}
				want := map[float32]float64{-1: math.Inf(-1), 0: -10 * math.Log10(2), 1: 0}[r]
				if *b.DB != want && !(math.Abs(*b.DB-want) < 1e-9) {
					t.Fatal(n, r, *b.DB, want)
				}
			}
		}
	}
}

func TestMonoBandsWeakReference(t *testing.T) {
	var meter MonoMeter
	left, right := make([]float32, 48000), make([]float32, 48000)
	for i := range left {
		phase := 2 * math.Pi * float64(i) / 48000
		fade := float64(min(i, len(left)-i, 1024)) / 1024
		main, weak := .25*math.Sin(100*phase), .00001*math.Sin(2000*phase)
		left[i], right[i] = float32((main+weak)*fade), float32((main-weak)*fade)
	}
	meter.Add(left, right)
	got := meter.Finish()
	if got[0].DB == nil || got[3].DB != nil {
		t.Fatal("a negligible band must not be reported as a deep null", got)
	}
}
