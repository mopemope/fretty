package dsp

import (
	"math"
	"testing"
)

// Offline only. The two models each advance exactly once per 48 kHz frame.
// Only the resampling FIRs and interleaved scratch run at 96 kHz.
type namProbe struct {
	even, odd     namProcessor
	up, down, cab *fir
	hi            [1024]float32
	phase         [512]float32
}

func halfBand() []float32 {
	// 97-tap Blackman-windowed half-band filter. Two 48-sample delays
	// at 96 kHz give a combined latency of 48 base-rate samples.
	h := make([]float32, 97)
	for i := range h {
		n := i - 48
		if n == 0 {
			h[i] = .5
		} else if n%2 != 0 {
			a := math.Pi * float64(n)
			h[i] = float32(math.Sin(a/2) / a * (.42 + .5*math.Cos(a/48) + .08*math.Cos(a/24)))
		}
	}
	return h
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
	p := &namProbe{even: load()}
	if len(ir) > 0 {
		p.cab = newFIR(ir)
	}
	if doubled {
		h := halfBand()
		p.odd, p.up, p.down = load(), newFIR(h), newFIR(h)
	}
	return p
}

func (p *namProbe) process(x []float32) {
	if p.odd == nil {
		p.even.Process(x, x)
	} else {
		h, y := p.hi[:2*len(x)], p.phase[:len(x)]
		for i, v := range x {
			h[2*i], h[2*i+1] = 2*v, 0
		}
		p.up.process(h)
		for i := range x {
			x[i], y[i] = h[2*i], h[2*i+1]
		}
		p.even.Process(x, x)
		p.odd.Process(y, y)
		for i, v := range x {
			h[2*i], h[2*i+1] = v, y[i]
		}
		p.down.process(h)
		for i := range x {
			x[i] = h[2*i]
		}
	}
	if p.cab != nil {
		p.cab.process(x)
	}
}

// The pair of symmetric FIRs contributes 96 high-rate samples per NAM.
const probeDelay = 48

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
	if diff != 0 && (doubled || padded) {
		rig.Mixer = &Mixer{Left: Lane{Pan: -100, DelaySamples: max(0, -diff) * probeDelay}, Right: Lane{Pan: 100, DelaySamples: max(0, diff) * probeDelay}}
	}
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	for i := range m.chain.stages {
		s := &m.chain.stages[i]
		if s.model == nil {
			continue
		}
		if doubled {
			data, _, err := rig.Blocks[i].ReadAsset()
			if err != nil {
				t.Fatal(err)
			}
			s.model = newNAMProbe(t, data, true, nil)
		} else if padded {
			s.model = &paddedNAM{s.model, laneState{delay: make([]float32, probeDelay)}}
		}
	}
	return m
}
