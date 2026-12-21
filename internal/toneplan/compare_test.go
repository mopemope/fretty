package toneplan

import (
	"math"
	"slices"
	"testing"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestFactorAlignment(t *testing.T) {
	// Bypassed stages only add exact delays, so require bitwise equality
	// even across a partial final block and the zero-padded flush.
	p := config.Preset{Rig: &dsp.Rig{}}
	for _, id := range []string{"first", "second"} {
		p.Rig.Blocks = append(p.Rig.Blocks, dsp.Block{ID: id, Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1, Bypass: true})
	}
	x := make([]float32, 48013)
	x[0], x[len(x)-1] = .25, -.5
	before := slices.Clone(x)
	rows, err := CompareRig(p, x, nil, []int{1, 2, 4})
	if err != nil || len(rows) != 3 {
		t.Fatal(rows, err)
	}
	if !slices.Equal(x, before) {
		t.Fatal("modified dry input")
	}
	for i, r := range rows {
		if r.Factor != 1<<i || r.Left.Peak != .5 || r.Right != r.Left || r.Delay != []int{0, 96, 96}[i] {
			t.Fatal(r)
		}
		if i > 0 && (r.DifferenceDB == nil || !math.IsInf(*r.DifferenceDB, -1)) {
			t.Fatal("not aligned", r)
		}
	}
	clear(x)
	rows, err = CompareRig(p, x, nil, []int{1, 2})
	if err != nil || rows[1].DifferenceDB != nil || rows[1].LUFS != nil {
		t.Fatal(rows, err)
	}
}
