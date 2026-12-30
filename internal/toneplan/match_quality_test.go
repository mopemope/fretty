package toneplan

import "testing"

// Both searches use the same target and deterministic renderer. Compare
// directly with the default fit, without hardware-specific golden values.
func checkMatchQuality(t testing.TB, riff, di []float32) {
	_, c, base := fixture(t)
	var targets []ToneSettings
	for _, d := range []int{-3, 3} {
		targets = append(targets,
			ToneSettings{Bass: d}, ToneSettings{Middle: d}, ToneSettings{Treble: d}, ToneSettings{Gain: d},
			ToneSettings{Controls: AmpControls{GainDB: d}},
			ToneSettings{Controls: AmpControls{Presence: d}},
			ToneSettings{Controls: AmpControls{Resonance: d}})
	}
	targets = append(targets,
		ToneSettings{Bass: 2, Treble: -1, Controls: AmpControls{Presence: 2}},
		ToneSettings{Gain: -2, Middle: 3, Controls: AmpControls{Resonance: -1}},
		ToneSettings{Treble: -3, Controls: AmpControls{GainDB: 3, Presence: -2, Resonance: 1}},
		ToneSettings{Bass: -3, Middle: 2, Controls: AmpControls{GainDB: -2, Resonance: 2}})
	_, windows := analyzeDI(di)
	for _, input := range []struct {
		name string
		dry  []float32
		w    diWindows
	}{
		{"riff", riff, diWindows{}}, {"DI", di, windows},
	} {
		var defaultSum, fitSum float64
		improved := 0
		for i, target := range targets {
			run := func(fit bool) *MatchReport {
				q := matchRequest{Base: base, Target: target.snapshot(base), FitAmp: fit}
				r := q.search(t.Context(), &Resolver{Catalog: c}, input.dry, input.w, Result{Version: 1, Code: "ok"})
				if r.Code != "ok" || r.Match == nil || r.Match.FitAmp != fit {
					t.Fatalf("%s target %d fit_amp=%t: %s", input.name, i+1, fit, r.Code)
				}
				return r.Match
			}
			plain, extended := run(false), run(true)
			extra := extended.Renders - plain.Renders
			if plain.Renders > 18 || extra < 0 || extra > 12 || plain.After.Distance < .01 && extra != 0 {
				t.Errorf("%s target %d: renders %d -> %d", input.name, i+1, plain.Renders, extended.Renders)
			}
			if extended.After.Distance > plain.After.Distance {
				t.Errorf("%s target %d: distance %.8f -> %.8f", input.name, i+1, plain.After.Distance, extended.After.Distance)
			}
			if extended.After.Distance < plain.After.Distance {
				improved++
			}
			defaultSum += plain.After.Distance
			fitSum += extended.After.Distance
		}
		t.Logf("%s: improved %d/%d, mean distance %.8f -> %.8f dB", input.name, improved, len(targets), defaultSum/float64(len(targets)), fitSum/float64(len(targets)))
		if improved == 0 {
			t.Errorf("%s: no improvement from amp controls", input.name)
		}
	}
}

func TestMatchAmpQuality(t *testing.T) {
	// Keep all 36 comparisons affordable under -race. The short DI includes
	// both levels. TestMatchAmp exercises full quiet and loud windows.
	di := steppedDI()
	mid := len(di) / 2
	checkMatchQuality(t, evaluationRiff()[:2400], di[mid-1200:mid+1200])
}

// Run the same comparison on the complete 4 s riff and 2 s DI with -benchtime=1x.
func BenchmarkMatchAmpQuality(b *testing.B) {
	for b.Loop() {
		checkMatchQuality(b, evaluationRiff(), steppedDI())
	}
}
