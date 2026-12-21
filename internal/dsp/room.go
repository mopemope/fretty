package dsp

import "math"

const (
	maxRoomTaps     = 2 * 48000
	partitionBudget = 8 << 20
	hop             = 128
	fftSize         = 2 * hop
)

// The direct first hop buys time to compute each next hop of the tail.
// Real inputs and kernels only require storing the nonnegative bins.
type spectrum [hop + 1]complex128
type fftTail struct {
	kernels, history     []spectrum
	work                 [fftSize]complex128
	partial              spectrum
	output, overlap      [hop]float64
	offset, write, valid int
}

func partitionBytes(n int) int {
	// Per channel, including the direct FIR and retained taps. 16 KiB
	// covers scratch, direct history, slice headers and control fields.
	return 16<<10 + 4*n + ((n-1)/hop)*2*(hop+1)*16
}

func newPartitioned(taps []float32) *fir {
	if len(taps) <= hop {
		return newFIR(taps)
	}
	f := newFIR(taps[:hop])
	n := (len(taps) - 1) / hop
	// New history is all zeros. Include every partition from the start so
	// transition admission measures steady-state cost during its short trial.
	tail := &fftTail{valid: n, kernels: make([]spectrum, n), history: make([]spectrum, n)}
	for i := range tail.kernels {
		clear(tail.work[:])
		start := (i + 1) * hop
		for j, v := range taps[start:min(start+hop, len(taps))] {
			tail.work[j] = complex(float64(v), 0)
		}
		transform(&tail.work, false)
		copy(tail.kernels[i][:], tail.work[:])
	}
	f.tail = tail
	f.length = len(taps)
	return f
}

func (r *fftTail) step(input float32) float64 {
	y := r.output[r.offset]
	r.work[r.offset] = complex(float64(input), 0)
	r.offset++
	switch r.offset {
	case hop / 2:
		// Only partition zero needs the current input. Start the sum with
		// completed hops while the second half of the input is still pending.
		clear(r.partial[:])
		r.accumulate(1, 1+r.nextValid()/2)
	case hop:
		r.offset = 0
		r.advance()
	}
	return y
}

func (r *fftTail) nextValid() int {
	return min(r.valid+1, len(r.history))
}

// Partition k uses the input k hops before the pending write.
func (r *fftTail) accumulate(start, end int) {
	slot := r.write - start
	if slot < 0 {
		slot += len(r.history)
	}
	for k := start; k < end; k++ {
		a, b := &r.history[slot], &r.kernels[k]
		for j := range a {
			r.partial[j] += a[j] * b[j]
		}
		if slot == 0 {
			slot = len(r.history)
		}
		slot--
	}
}

func (r *fftTail) advance() {
	r.valid = r.nextValid()
	r.accumulate(1+r.valid/2, r.valid)
	clear(r.work[hop:])
	transform(&r.work, false)
	copy(r.history[r.write][:], r.work[:])
	for j, v := range r.partial[:] {
		r.work[j] = v + r.work[j]*r.kernels[0][j]
	}
	r.write = (r.write + 1) % len(r.history)
	for j := 1; j < hop; j++ {
		v := r.work[j]
		r.work[fftSize-j] = complex(real(v), -imag(v))
	}
	transform(&r.work, true)
	for j := range hop {
		r.output[j] = r.overlap[j] + real(r.work[j])/fftSize
		r.overlap[j] = real(r.work[j+hop]) / fftSize
	}
}

func (f *fir) reset() {
	clear(f.history)
	if r := f.tail; r != nil {
		// Invalidate the large ring in constant time. Both work and partial
		// are overwritten before use, even after an incomplete hop.
		r.offset, r.valid = 0, 0
		clear(r.output[:])
		clear(r.overlap[:])
	}
}

var roots = func() (w [hop]complex128) {
	for i := range w {
		s, c := math.Sincos(-2 * math.Pi * float64(i) / fftSize)
		w[i] = complex(c, s)
	}
	return
}()

// Fixed-size radix-2 FFT. The inverse is scaled when adding the overlap.
func transform(x *[fftSize]complex128, inverse bool) {
	for i, j := 1, 0; i < fftSize; i++ {
		bit := fftSize / 2
		for j&bit != 0 {
			j ^= bit
			bit >>= 1
		}
		j ^= bit
		if i < j {
			x[i], x[j] = x[j], x[i]
		}
	}
	for half := 1; half < fftSize; half *= 2 {
		for j := 0; j < half; j++ {
			w := roots[j*(hop/half)]
			if inverse {
				w = complex(real(w), -imag(w))
			}
			for i := j; i < fftSize; i += 2 * half {
				a, b := x[i], w*x[i+half]
				x[i], x[i+half] = a+b, a-b
			}
		}
	}
}

// Reserve Room/Reverb first, regardless of stage order. Auto alignment has
// already copied the complete direct taps into its own probe. Upgrading a
// Cab is optional, so a tight budget never invalidates a working Rig.
func (c *chain) partitionCabs(remaining int) {
	// Shorter Cabs save less work. Keep the original allocation order
	// for long Cabs before spending the remaining budget on shorter ones.
	const minFFTTaps, priorityTaps = 384, 512
	remaining = c.partitionCabRange(priorityTaps, maxTaps, remaining)
	c.partitionCabRange(minFFTTaps, priorityTaps-1, remaining)
}

func (c *chain) partitionCabRange(minLength, maxLength, remaining int) int {
	for i := range c.stages {
		s := &c.stages[i]
		if s.ir == nil || s.ir.tail != nil || s.ir.length < minLength || s.ir.length > maxLength {
			continue
		}
		first := !s.ir.pureDelay()
		second := s.second != nil && !s.second.ir.pureDelay()
		cost := partitionBytes(s.ir.length)
		if first && second {
			cost *= 2
		}
		if (!first && !second) || cost > remaining {
			continue
		}
		remaining -= cost
		if first {
			s.ir = newPartitioned(s.ir.taps)
		}
		if second {
			s.second.ir = newPartitioned(s.second.ir.taps)
		}
	}
	return remaining
}

// A single delayed tap must produce exact zeros around its impulse.
// A gain at sample zero is already exact in the direct head.
func (f *fir) pureDelay() bool {
	if f.taps[0] != 0 {
		return false
	}
	seen := false
	for _, v := range f.taps {
		if v == 0 {
			continue
		}
		if seen {
			return false
		}
		seen = true
	}
	return true
}
