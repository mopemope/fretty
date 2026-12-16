package dsp

import "testing"

type countingProcessor struct{ frames int }

func (p *countingProcessor) Process(in, out []float32) { p.frames += len(in); copy(out, in) }

func TestSplitSharedOnce(t *testing.T) {
	blocks := []Block{}
	for _, name := range []string{"pre", "left", "right"} {
		b := Block{ID: name, Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1}
		if name != "pre" {
			b.Branch = name
		}
		blocks = append(blocks, b)
	}
	m, err := (Rig{Blocks: blocks}).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	pre := &countingProcessor{}
	m.chain.stages[0].model = pre
	m.SetMuted(false)
	x := make([]float32, 1025)
	if !m.Process(x, x) || pre.frames != len(x) {
		t.Fatal(pre.frames)
	}
}

func TestSplitCalibration(t *testing.T) {
	r := Rig{Blocks: []Block{{Kind: "nam"}, {Kind: "nam", Branch: "left"}, {Kind: "nam", Branch: "right"}}}
	if !r.hasReceiver(0) || r.hasReceiver(1) {
		t.Fatal("cross-branch calibration")
	}
	r.Blocks[2].Kind = "ir"
	if r.hasReceiver(0) {
		t.Fatal("missing right receiver")
	}
}
