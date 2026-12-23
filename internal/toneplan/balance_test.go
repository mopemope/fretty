package toneplan

import (
	"encoding/json/v2"
	"math"
	"testing"

	"github.com/mopemope/fretty.go/internal/riff"
)

func TestBalance(t *testing.T) {
	// Exact powers of two in both channels. Allow only double-precision
	// rounding in the logarithms, not a change in balance from gain alone.
	const tolerance = 1e-12
	base := Measurement{Code: "ok", Left: Channel{RMS: .1}, Right: Channel{RMS: .1}, LUFS: new(-20.)}
	louder := Measurement{Code: "ok", Left: Channel{RMS: .2}, Right: Channel{RMS: .2}, LUFS: new(-14.)}
	for _, part := range riff.Sections() {
		base.Sections = append(base.Sections, Section{Name: part.Name, Bands: [3]float64{.1, .05, .025}})
		louder.Sections = append(louder.Sections, Section{Name: part.Name, Bands: [3]float64{.2, .1, .05}})
	}
	d := relative(louder, base, 3)
	if d == nil || d.Reference != 3 || math.Abs(d.RMS-20*math.Log10(2)) > tolerance || d.Loudness == nil || *d.Loudness != 6 {
		t.Fatal(d)
	}
	for _, change := range []*float64{d.Low, d.Mid, d.High} {
		if change == nil || math.Abs(*change) > tolerance {
			t.Fatal("gain changed spectral balance", change)
		}
	}
	// Only the 1.25-second chord changes. Its contribution is 5/16.
	louder.Sections[4].Bands[0] *= 2
	louder.LUFS = nil
	for i := range louder.Sections {
		louder.Sections[i].Bands[2] = 0
	}
	d = relative(louder, base, 1)
	if d.Low == nil || math.Abs(*d.Low-10*math.Log10(1+3.*5/16)) > tolerance || d.High != nil || d.Loudness != nil {
		t.Fatal(d)
	}
	if _, err := json.Marshal(d); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []Measurement{{Code: "ok"}, {Code: "silent"}, {Code: "non_finite"}, {Code: "prepare_failed"}} {
		if relative(base, bad, 1) != nil || relative(bad, base, 1) != nil {
			t.Fatal("compared unavailable audio")
		}
	}
}
