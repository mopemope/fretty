package nam

import (
	"math"
	"slices"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/riff"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

// Compare the same pinned capture at each factor. This is an offline
// measurement, independent of Core's 1x waveform conformance check.
func TestNAMFactors(t *testing.T) {
	path, hash := modelPath, syntheticHash
	if *rig != "" {
		path, hash = *rig, rigHash
	}
	r := dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, SHA256: hash, Mix: 1}}}
	factors := []int{1, 2, 4}
	rows, err := toneplan.CompareRig(config.Preset{Rig: &r}, riff.Extended(), nil, factors)
	if err != nil || len(rows) != len(factors) {
		t.Fatal(err, len(rows))
	}
	toneplan.MatchLoudness(rows)
	for i, row := range rows {
		if row.Factor != factors[i] || row.LUFS == nil || row.Trim == nil || row.Delay != []int{0, 48, 48}[i] {
			t.Fatalf("missing measurement %+v", row)
		}
		t.Logf("%dx delay %d samples, %.2f LUFS, true peak %.5f, matched trim %.2f dB", row.Factor, row.Delay, *row.LUFS, row.TruePeak, *row.Trim)
		if row.DifferenceDB != nil {
			t.Logf("%dx to %dx relative RMS difference before trim %.2f dB", factors[i-1], row.Factor, *row.DifferenceDB)
		}
		for _, hz := range []float64{9375, 10375, 11625} {
			a := factorTone(t, r, row.Factor, hz, 128)
			if !slices.Equal(a, factorTone(t, r, row.Factor, hz, 17)) {
				t.Fatal("block dependent", row.Factor, hz)
			}
			// 80 ms contains whole periods for the fundamental and folded third.
			amplitude := func(freq float64) float64 {
				var re, im float64
				for j, v := range a {
					sn, cs := math.Sincos(2 * math.Pi * freq * float64(j) / 48000)
					re += cs * float64(v)
					im += sn * float64(v)
				}
				return math.Hypot(re, im)
			}
			fundamental := amplitude(hz)
			if !(fundamental > 0) {
				t.Fatal("missing fundamental", hz)
			}
			fold := 20 * math.Log10(amplitude(48000-3*hz)/fundamental)
			t.Logf("%dx %.0f Hz folded third %.2f dBc", row.Factor, hz, fold)
			if hash == syntheticHash && row.Factor > 1 && !(fold < -70) {
				t.Error("synthetic folded third", fold)
			}
		}
	}
}

func factorTone(t *testing.T, r dsp.Rig, factor int, hz float64, block int) []float32 {
	t.Helper()
	m, err := new(dsp.RigBuilder).PrepareFactor(r, factor)
	if err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	const warm = 1024
	x := make([]float32, warm+3840+m.OversampleDelay())
	for i := range x {
		x[i] = float32(.5 * math.Sin(2*math.Pi*hz*float64(i)/48000))
	}
	for i := 0; i < len(x); i += block {
		b := x[i:min(i+block, len(x))]
		if !m.Process(b, b) {
			t.Fatal("model fault")
		}
	}
	return x[warm+m.OversampleDelay():]
}
