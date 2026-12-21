package riff

import (
	"math"
	"slices"
	"testing"
)

func TestExtended(t *testing.T) {
	x := Extended()
	if len(x) != 4*Rate || !slices.Equal(x, Extended()) || slices.Equal(x, Dry()) {
		t.Fatal("phrase")
	}
	var end int
	for _, s := range Sections() {
		if s.Start != end || x[s.Start] != 0 || x[s.End-1] != 0 {
			t.Fatal("edge", s)
		}
		end = s.End
		y := x[s.Start:s.End]
		peak := max(slices.Max(y), -slices.Min(y))
		if !(peak < .5) || (peak == 0) != (s.Name == "silence") {
			t.Fatal(s, peak)
		}
	}
	if end != len(x) {
		t.Fatal("incomplete")
	}
	for i, soft := range x[:Rate/2] {
		if math.Abs(float64(soft)*10-float64(x[i+Rate/2])) > 1e-7 {
			t.Fatal("dynamics", i)
		}
	}
}
