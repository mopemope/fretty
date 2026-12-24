package dsp

import "math"

// Polyphase resampling. Phase k samples the interpolated input at
// n+k/factor. Each model advances once per base-rate frame.
type highPhase struct {
	model   namProcessor
	taps    [namDelay]float32
	history [2 * namDelay]float32
	buf     [512]float32
}

type highNAM struct {
	phases  []highPhase
	up      phaseHistory
	downPos int // all nonzero phases advance together
	sum     firSums
	center  laneState
	alignedDry
}

func newHighNAM(models []namProcessor, merged bool) *highNAM {
	f := len(models)
	p := &highNAM{phases: make([]highPhase, f)}
	p.alignedDry.init(merged)
	p.center.delay = make([]float32, namDelay/2)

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

func (p *highNAM) Process(in, out []float32) {
	f := len(p.phases)
	for i := 0; i < len(in); {
		h, n := p.up.reserve(len(in) - i)
		for j, x := range in[i : i+n] {
			scaled := float32(f) * x
			if !finite(scaled) {
				out[0] = float32(math.NaN())
				return
			}
			h[n-1-j] = scaled
		}
		for j := range n {
			out[i+j] = h[namDelay/2+n-1-j] / float32(f)
		}
		for k := 1; k < f; k++ {
			ph := &p.phases[k]
			clear(p.sum[:n])
			p.sum.add(n, ph.taps[:], h)
			for j := range n {
				v := float32(p.sum[n-1-j])
				if !finite(v) {
					out[0] = float32(math.NaN())
					return
				}
				ph.buf[i+j] = v
			}
		}
		copy(h[namDelay:], h[:n])
		i += n
	}
	p.phases[0].model.Process(out, out)
	for k := 1; k < f; k++ {
		ph := &p.phases[k]
		x := ph.buf[:len(out)]
		ph.model.Process(x, x)
	}
	for i := 0; i < len(out); {
		pos, n := phaseGroup(p.downPos, len(out)-i)
		p.downPos = pos
		var mixed firSums
		for j, x := range out[i : i+n] {
			if !finite(x) {
				out[0] = float32(math.NaN())
				return
			}
			mixed[n-1-j] = float64(p.center.push(x)) / float64(f)
		}
		// Each phase starts one frame back. Finish its dot product
		// before adding to mixed to keep the scalar rounding order.
		for k := 1; k < f; k++ {
			ph := &p.phases[k]
			h := ph.history[pos : pos+namDelay+n]
			for j, v := range ph.buf[i : i+n] {
				if !finite(v) {
					out[0] = float32(math.NaN())
					return
				}
				h[n-1-j] = v
			}
			clear(p.sum[:n])
			p.sum.add(n, p.phases[f-k].taps[:], h[1:])
			for j := range n {
				mixed[j] += p.sum[j]
			}
			copy(h[namDelay:], h[:n])
		}
		for j := range n {
			out[i+j] = float32(mixed[n-1-j])
		}
		i += n
	}
}

func (p *highNAM) resetFilters() {
	p.up = phaseHistory{}
	p.downPos = 0
	p.center.filled = 0
	for i := range p.phases {
		clear(p.phases[i].history[:])
	}
}
