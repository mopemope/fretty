package dsp

import "testing"

type namProbe struct {
	model namProcessor
	cab   *fir
}

func newNAMProbe(t testing.TB, data []byte, doubled bool, ir []float32) *namProbe {
	t.Helper()
	load := func() namProcessor {
		m, err := NewNAM(data)
		if err != nil {
			t.Fatal(err)
		}
		return m.model
	}
	p := &namProbe{model: load()}
	if len(ir) > 0 {
		p.cab = newFIR(ir)
	}
	if doubled {
		p.model = newDoubleNAM(p.model, load(), false)
	}
	return p
}

func (p *namProbe) process(x []float32) {
	p.model.Process(x, x)
	if p.cab != nil {
		p.cab.process(x)
	}
}

// The pair of symmetric FIRs contributes 96 high-rate samples per NAM.
const probeDelay = namDelay

func (p *namProbe) Process(in, out []float32) {
	copy(out, in)
	p.process(out)
}

// A 1x reference padded to the latency of the corresponding 2x graph.
// This delay must already be running before the fade starts.
type paddedNAM struct {
	namProcessor
	delay laneState
}

func (p *paddedNAM) Process(in, out []float32) {
	p.namProcessor.Process(in, out)
	for i, v := range out {
		out[i] = p.delay.push(v)
	}
}

// PrepareNAMProbe only accepts the fixed, full-wet benchmark topology.
// Cab IRs remain in the original chain. A negative stage count difference
// delays the left lane; shared pre/post stages contribute equally to both.
func PrepareNAMProbe(t testing.TB, rig Rig, doubled, padded bool) *Mono {
	t.Helper()
	if rig.Mixer != nil || doubled && padded {
		t.Fatal("unsupported probe configuration")
	}
	var diff int
	for _, b := range rig.Blocks {
		if b.Kind != "nam" {
			continue
		}
		if b.Mix != 1 || b.Bypass || b.Size != "" {
			t.Fatal("expected active full-wet default NAM")
		}
		switch b.Branch {
		case "left":
			diff++
		case "right":
			diff--
		}
	}
	if doubled {
		m, err := rig.Prepare2x()
		if err != nil {
			t.Fatal(err)
		}
		return m
	}
	if diff != 0 && padded {
		rig.Mixer = &Mixer{Left: Lane{Pan: -100, DelaySamples: max(0, -diff) * probeDelay}, Right: Lane{Pan: 100, DelaySamples: max(0, diff) * probeDelay}}
	}
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	for i := range m.chain.stages {
		s := &m.chain.stages[i]
		if padded && s.model != nil {
			s.model = &paddedNAM{s.model, laneState{delay: make([]float32, probeDelay)}}
		}
	}
	return m
}
