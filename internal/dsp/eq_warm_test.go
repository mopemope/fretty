package dsp

import (
	"math"
	"slices"
	"testing"
)

func bassFilter(t *testing.T, hz, q float64) filters {
	t.Helper()
	var f filters
	if err := f.add(Band{Kind: "low_cut", Hz: hz, Q: q, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	return f
}

func TestEQLowCutEdit(t *testing.T) {
	old, next := bassFilter(t, 80, math.Sqrt(.5)), bassFilter(t, 90, math.Sqrt(.5))
	for j := range 12 {
		const at = 6000
		x := make([]float32, at+1680)
		for i := range x {
			x[i] = float32(.25 * math.Sin(2*math.Pi*(82*float64(i)/48000+float64(j)/12)))
		}
		ref := slices.Clone(x)
		var steady equalizer
		if !steady.process(ref, &next) {
			t.Fatal("reference")
		}
		render := func(block int) []float32 {
			var e equalizer
			out := slices.Clone(x)
			if !e.process(out[:at], &old) {
				t.Fatal("prime")
			}
			for part := range slices.Chunk(out[at:], block) {
				if !e.process(part, &next) {
					t.Fatal("transition")
				}
			}
			return out
		}
		out := render(2048)
		if !slices.Equal(out, render(43)) {
			t.Fatal("split")
		}
		var err, power, peak float64
		for i := at; i < len(x); i++ {
			peak = max(peak, math.Abs(float64(out[i])))
			if i >= at+720 {
				d := float64(out[i] - ref[i])
				err += d * d
				power += float64(ref[i] * ref[i])
			}
		}
		// After 15 ms the transient must be below -70 dB relative
		// to steady state, with no overshoot above the dry peak.
		if peak > .25 || err > power*1e-7 {
			t.Fatalf("phase %d, peak %.5g, relative error %.2f dB", j, peak, 10*math.Log10(err/power))
		}
	}
}

func TestEQWarmBounds(t *testing.T) {
	for _, q := range []float64{1, 3, 10} {
		var e equalizer
		old, next := bassFilter(t, 70, q), bassFilter(t, 80, q)
		last := next
		if q == 1 {
			last = bassFilter(t, 80, 1.1)
		}
		x := tone(3000)
		if !e.process(x[:500], &old) || !e.process(x[500:501], &next) {
			t.Fatal("edit")
		}
		if (q == 1) != (e.catchup > 0) {
			t.Fatal("unexpected warmup", q)
		}
		if !e.process(x[501:], &last) || e.active.filters != last || e.remaining != 0 {
			t.Fatal("latest edit", q)
		}
		if q == 1 {
			if a := testing.AllocsPerRun(100, func() {
				e.process(x[:720], &next)
				e.process(x[720:1440], &last)
			}); a != 0 {
				t.Fatal(a)
			}
			e.process(x[:3], &next)
			e.muteMaster(&plan{})
			if e.valid != 0 || e.catchup != 0 || e.remaining != 0 {
				t.Fatal("stale history")
			}
		}
	}
}
