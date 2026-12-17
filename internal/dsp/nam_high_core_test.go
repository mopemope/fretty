package dsp

import (
	"math"
	"testing"
)

// Offline polyphase probe. Phase k samples the interpolated input at
// n+k/factor. Each model advances once per base-rate frame.
type highPhase struct {
	model   namProcessor
	taps    [namDelay]float32
	history phaseHistory
	buf     [512]float32
}

type highNAM struct {
	phases      []highPhase
	up          phaseHistory
	center, dry laneState
}

func newHighNAM(models []namProcessor) *highNAM {
	f := len(models)
	p := &highNAM{phases: make([]highPhase, f)}
	p.center.delay = make([]float32, namDelay/2)
	p.dry.delay = make([]float32, namDelay)
	// Blackman-windowed low-pass, 48*f+1 taps. Phase zero has
	// only one nonzero tap, 1/f at the center.
	for k, m := range models {
		ph := &p.phases[k]
		ph.model = m
		if k == 0 {
			continue
		}
		for j := range ph.taps {
			a := math.Pi * float64(j*f+k-namDelay*f/2)
			w := a / float64(namDelay*f/2)
			ph.taps[j] = float32(math.Sin(a/float64(f)) / a * (.42 + .5*math.Cos(w) + .08*math.Cos(2*w)))
		}
	}
	return p
}

func highDot(taps, x *[namDelay]float32) float64 {
	var sum float64
	for j, v := range taps {
		sum += float64(v) * float64(x[j])
	}
	return sum
}

func (p *highNAM) Process(in, out []float32) {
	f := len(p.phases)
	for i, x := range in {
		p.dry.push(x)
		p.up.push(float32(f) * x)
		h := p.up.window()
		out[i] = h[namDelay/2] / float32(f)
		for k := 1; k < f; k++ {
			ph := &p.phases[k]
			ph.buf[i] = float32(highDot(&ph.taps, h))
			if !finite(ph.buf[i]) {
				out[0] = float32(math.NaN())
				return
			}
		}
	}
	p.phases[0].model.Process(out, out)
	for k := 1; k < f; k++ {
		ph := &p.phases[k]
		x := ph.buf[:len(out)]
		ph.model.Process(x, x)
	}
	for i, x := range out {
		if !finite(x) {
			out[0] = float32(math.NaN())
			return
		}
		sum := float64(p.center.push(x)) / float64(f)
		// Tap j*f+(f-k) reads phase k at n-1-j, before pushing n.
		for k := 1; k < f; k++ {
			ph := &p.phases[k]
			if !finite(ph.buf[i]) {
				out[0] = float32(math.NaN())
				return
			}
			sum += highDot(&p.phases[f-k].taps, ph.history.window())
			ph.history.push(ph.buf[i])
		}
		out[i] = float32(sum)
	}
}

// PrepareHighProbe is linked into audio tests via -overlay only.
// The filter pair adds the same 48 frames per stage as Prepare2x.
func PrepareHighProbe(t testing.TB, r Rig, f int) *Mono {
	t.Helper()
	if f != 2 && f != 4 && f != 8 {
		t.Fatal("unsupported factor")
	}
	m, err := r.Prepare2x()
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for i, b := range r.Blocks {
		if b.Branch != "" || b.Bypass || b.Mix != 1 || b.Size != "" {
			t.Fatal("expected full-wet serial fixture")
		}
		if b.Kind != "nam" {
			continue
		}
		count++
		if f == 2 {
			continue
		}
		s := &m.chain.stages[i]
		d := s.model.(*doubleNAM)
		models := []namProcessor{d.even, d.odd}
		data, _, err := r.ReadBlockAsset(i)
		if err != nil {
			t.Fatal(err)
		}
		for len(models) < f {
			next, err := NewNAM(data)
			if err != nil {
				t.Fatal(err)
			}
			models = append(models, next.model)
		}
		s.model = newHighNAM(models)
	}
	if count == 0 || m.OversampleDelay() != count*namDelay {
		t.Fatal("unexpected delay")
	}
	return m
}
