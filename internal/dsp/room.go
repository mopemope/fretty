package dsp

import (
	"math"
	"math/bits"
)

const (
	maxRoomTaps     = 2 * 48000
	partitionBudget = 8 << 20
	hop             = 128
	fftSize         = 2 * hop
	lateOrder       = 10
	lateHop         = 1 << (lateOrder - 1)
	longRoom        = 16384
)

// The direct first hop buys time to compute each next hop of the tail.
// Real inputs and kernels only require storing the nonnegative bins.
type fftTail struct {
	kernels, history            []complex128 // packed partitions of size+1 bins
	work, partial               []complex128
	output, overlap             []float64
	offset, write, valid, count int
	late                        *fftTail
}

func partitionBytes(n int) int {
	// Per channel, including the direct FIR and retained taps. 16 KiB
	// covers scratch, direct history, slice headers and control fields.
	return 16<<10 + 4*n + ((n-1)/hop)*2*(hop+1)*16
}

// The two sets of work, partial, output and overlap buffers take just
// over 40 KiB. Allow another 4 KiB for the direct history and headers.
// Count the last, possibly padded partition at its full size.
func lateExtra(n int) int {
	bins := (lateHop/hop-1)*(hop+1) + ((n-1)/lateHop)*(lateHop+1)
	return (44 << 10) + 4*n + bins*2*16 - partitionBytes(n)
}

func (c *chain) partitionRooms(blocks []Block, remaining int) int {
	// Keep the uniform layout as a fallback for tightly packed Rigs.
	for i, b := range blocks {
		if b.Kind != "ir" || b.irLimit() != maxRoomTaps {
			continue
		}
		s := &c.stages[i]
		cost := lateExtra(len(s.ir.taps))
		if s.second != nil {
			cost *= 2
		}
		large := len(s.ir.taps) >= longRoom && cost <= remaining
		if large {
			remaining -= cost
		}
		s.ir = partitionIR(s.ir.taps, large)
		if s.second != nil {
			s.second.ir = partitionIR(s.second.ir.taps, large)
		}
	}
	return remaining
}

func newPartitioned(taps []float32) *fir {
	return partitionIR(taps, len(taps) >= longRoom)
}

func partitionIR(taps []float32, large bool) *fir {
	if len(taps) <= hop {
		return newFIR(taps)
	}
	f := newFIR(taps[:hop])
	f.length = len(taps)
	if large {
		// Each tail starts exactly one of its own hops after sample zero.
		f.tail = newTail(taps[:lateHop], hop)
		f.tail.late = newTail(taps, lateHop)
	} else {
		f.tail = newTail(taps, hop)
	}
	return f
}

func newTail(taps []float32, size int) *fftTail {
	n := (len(taps) - 1) / size
	bins := size + 1
	// Include zero history in admission probes to charge steady-state work.
	r := &fftTail{
		valid: n, count: n,
		kernels: make([]complex128, n*bins), history: make([]complex128, n*bins),
		work: make([]complex128, 2*size), partial: make([]complex128, bins),
		output: make([]float64, size), overlap: make([]float64, size),
	}
	for i := range n {
		clear(r.work)
		start := (i + 1) * size
		for j, v := range taps[start:min(start+size, len(taps))] {
			r.work[j] = complex(float64(v), 0)
		}
		transform(r.work, false)
		copy(r.kernels[i*bins:(i+1)*bins], r.work)
	}
	return r
}

func (r *fftTail) step(input float32) float64 {
	y := r.push(input)
	if r.late != nil {
		y += r.late.push(input)
	}
	return y
}

func (r *fftTail) push(input float32) float64 {
	y := r.output[r.offset]
	r.work[r.offset] = complex(float64(input), 0)
	r.offset++
	// Only partition zero needs the pending input. Spread completed
	// partitions evenly across 64-frame chunks in either hop size.
	const chunk = hop / 2
	if r.offset%chunk == 0 {
		if r.offset == chunk {
			clear(r.partial)
		}
		size := len(r.output)
		n := min(r.valid+1, r.count)
		r.accumulate(1+n*(r.offset-chunk)/size, min(n, 1+n*r.offset/size))
		if r.offset == size {
			r.valid = n
			r.offset = 0
			r.advance()
		}
	}
	return y
}

// All three slices contain the same number of complex bins, including
// DC and Nyquist. Each bin accumulates partitions in the original order.
var addSpectrum = addSpectrumGo

func addSpectrumGo(sum, a, b []complex128) {
	for i := range sum {
		sum[i] += a[i] * b[i]
	}
}

// Partition k uses the input k hops before the pending write.
func (r *fftTail) accumulate(start, end int) {
	bins := len(r.partial)
	slot := r.write - start
	if slot < 0 {
		slot += r.count
	}
	for k := start; k < end; k++ {
		a, b := r.history[slot*bins:(slot+1)*bins], r.kernels[k*bins:(k+1)*bins]
		addSpectrum(r.partial, a, b)
		if slot == 0 {
			slot = r.count
		}
		slot--
	}
}

func (r *fftTail) advance() {
	size, bins := len(r.output), len(r.partial)
	clear(r.work[size:])
	transform(r.work, false)
	copy(r.history[r.write*bins:(r.write+1)*bins], r.work)
	for j, v := range r.partial {
		r.work[j] = v + r.work[j]*r.kernels[j]
	}
	r.write = (r.write + 1) % r.count
	for j := 1; j < size; j++ {
		v := r.work[j]
		r.work[len(r.work)-j] = complex(real(v), -imag(v))
	}
	transform(r.work, true)
	scale := 1 / float64(len(r.work))
	for j := range size {
		r.output[j] = r.overlap[j] + real(r.work[j])*scale
		r.overlap[j] = real(r.work[j+size]) * scale
	}
}

func (f *fir) reset() {
	clear(f.history)
	f.pos = 0
	for r := f.tail; r != nil; r = r.late {
		// Invalidate the large ring in constant time. Both work and partial
		// are overwritten before use, even after an incomplete hop.
		r.offset, r.valid = 0, 0
		clear(r.output)
		clear(r.overlap)
	}
}

var roots = func() (w [lateHop]complex128) {
	for i := range w {
		s, c := math.Sincos(-2 * math.Pi * float64(i) / (2 * lateHop))
		w[i] = complex(c, s)
	}
	return
}()

// Each power-of-two transform up to the late partitions also covers
// the smaller chord analysis windows. Share the swaps across all Rigs.
type fftSwap struct{ i, j uint16 }

var fftSwaps = func() (plans [lateOrder + 1][]fftSwap) {
	for order := range plans {
		n := 1 << order
		pairs := make([]fftSwap, 0, n/2)
		for i := 1; i < n; i++ {
			j := bits.Reverse16(uint16(i)) >> (16 - order)
			if uint16(i) < j {
				pairs = append(pairs, fftSwap{uint16(i), j})
			}
		}
		plans[order] = pairs
	}
	return
}()

// Radix-2 FFT. The inverse is scaled when adding the overlap.
func transform(x []complex128, inverse bool) {
	n := len(x)
	for _, p := range fftSwaps[bits.TrailingZeros(uint(n))] {
		x[p.i], x[p.j] = x[p.j], x[p.i]
	}
	for half := 1; half < n; half *= 2 {
		for j := 0; j < half; j++ {
			w := roots[j*(lateHop/half)]
			if inverse {
				w = complex(real(w), -imag(w))
			}
			for i := j; i < n; i += 2 * half {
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
