package toneplan

import (
	"math"
	"slices"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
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
	p.Rig.Drive2x = true
	for i, factor := range []int{1, 2, 4} {
		r, err := RenderRig(t.Context(), p, x, nil, factor, 120, 0)
		if err != nil || r.Delay != rows[i].Delay+48 || !slices.Equal(r.Audio[0], before) || !slices.Equal(r.Audio[1], before) {
			t.Fatal("Drive delay compensation", factor, r.Delay, err)
		}
	}
	p.Rig.Drive2x = false
	clear(x)
	rows, err = CompareRig(p, x, nil, []int{1, 2})
	if err != nil || rows[1].DifferenceDB != nil || rows[1].LUFS != nil {
		t.Fatal(rows, err)
	}
}

func TestRenderLoopSyncedDelay(t *testing.T) {
	p := config.Preset{Rig: &dsp.Rig{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 10, Sync: "1/8.", Mix: 1}}, Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1, Bypass: true}}}}
	dry := make([]float32, 24000)
	dry[500] = .5
	out, _, err := RenderLoop(t.Context(), p, dry, nil, 100)
	if err != nil {
		t.Fatal(err)
	}
	for _, track := range out {
		if track[500] != 0 || track[500+21600] != .5 {
			t.Fatal("expected 450 ms at 100 BPM")
		}
	}
}

func TestCompareReampTempo(t *testing.T) {
	p := config.Preset{Rig: &dsp.Rig{FX: dsp.FX{Delay: dsp.Delay{Enabled: true, TimeMS: 10, Sync: "1/8.", Mix: 1}}, Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1, Bypass: true}}}}
	for bpm, delay := range map[int]int{90: 24000, 120: 18000} {
		dry := make([]float32, delay+1024)
		dry[500] = .5
		out, _, err := RenderLoop(t.Context(), p, dry, nil, bpm)
		if err != nil || out[0][500+delay] != .5 {
			t.Fatal(bpm, err)
		}
		for _, n := range []int{500 + delay, 501 + delay} {
			rows, err := CompareRigAtTempo(p, dry[:n], nil, []int{1, 2, 4}, bpm)
			if err != nil || len(rows) != 3 {
				t.Fatal(err)
			}
			want := 0.
			if n > 500+delay {
				want = .5
			}
			for _, row := range rows {
				if row.Left.Peak != want || row.Right.Peak != want {
					t.Fatal(bpm, n, row)
				}
			}
		}
	}
}
