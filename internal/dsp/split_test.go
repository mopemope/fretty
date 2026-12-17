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

type mergeSpy struct {
	calls int
	input [3]float32
}

func (s *mergeSpy) Process(input, output []float32) {
	s.calls++
	copy(s.input[:], input)
	for i, v := range input {
		output[i] = v * v
	}
}

func TestMergeNAM(t *testing.T) {
	var rig Rig
	for _, branch := range []string{"left", "right", "post"} {
		rig.Blocks = append(rig.Blocks, Block{ID: branch, Branch: branch, Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1})
	}
	if !rig.hasReceiver(0) || !rig.hasReceiver(1) || rig.hasReceiver(2) {
		t.Fatal("calibration paths")
	}
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	spy := &mergeSpy{}
	for i, gain := range []float32{1, -.5} {
		s := &m.chain.stages[i]
		s.model = nil
		s.ir = newFIR([]float32{gain})
	}
	m.chain.stages[2].model = spy
	m.SetMuted(false)
	l, r := []float32{1, -.5, 0}, make([]float32, 3)
	if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); !ok || spy.calls != 1 || spy.input != [3]float32{.25, -.125, 0} {
		t.Fatal(spy)
	}
	for i, v := range spy.input {
		if l[i] != v*v || r[i] != l[i] {
			t.Fatal(l, r)
		}
	}
}
