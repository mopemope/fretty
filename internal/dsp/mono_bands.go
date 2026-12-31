package dsp

import "math"

// MonoBands compares the power of (L+R)/2 with the mean channel power.
// A missing reference is distinct from a complete null (-Inf).
type MonoBands [6]struct {
	Low, High int
	DB        *float64
}

func (bands MonoBands) Deepest() int {
	best := -1
	for i, b := range bands {
		if b.DB != nil && (best < 0 || *b.DB < *bands[best].DB) {
			best = i
		}
	}
	return best
}

const monoFFT = 2048
const monoHop = monoFFT / 2

var monoEdges = [...]int{0, 160, 400, 1200, 3000, 6000, 24000}
var monoWindow = func() (w [monoFFT]float64) {
	for i := range w {
		w[i] = .5 - .5*math.Cos(2*math.Pi*float64(i)/monoFFT)
	}
	return
}()

// MonoMeter is for offline stereo measurements at 48 kHz. Its zero
// value starts with half a window of silence to retain the first sample.
type MonoMeter struct {
	left, right  [monoFFT]float32
	l, r         [monoFFT]complex128
	used         int
	stereo, mono [len(MonoBands{})]float64
}

// Add consumes equal-length channels in any block size.
func (m *MonoMeter) Add(left, right []float32) {
	for len(left) > 0 {
		n := min(len(left), monoHop-m.used)
		copy(m.left[monoHop+m.used:], left[:n])
		copy(m.right[monoHop+m.used:], right[:n])
		m.used += n
		if m.used == monoHop {
			m.window()
		}
		left, right = left[n:], right[n:]
	}
}

func (m *MonoMeter) window() {
	for i, w := range monoWindow {
		m.l[i] = complex(w*float64(m.left[i]), 0)
		m.r[i] = complex(w*float64(m.right[i]), 0)
	}
	transform(m.l[:], false)
	transform(m.r[:], false)
	power := func(x complex128) float64 { return real(x)*real(x) + imag(x)*imag(x) }
	b := 0
	for k := 0; k <= monoHop; k++ {
		if b+1 < len(m.stereo) && k*48000 >= monoEdges[b+1]*monoFFT {
			b++
		}
		// Positive bins except Nyquist also have a negative partner.
		weight := 2.0
		if k == 0 || k == monoHop {
			weight = 1
		}
		l, r := m.l[k], m.r[k]
		m.stereo[b] += weight * (power(l) + power(r)) * .5
		m.mono[b] += weight * power(l+r) * .25
	}
	copy(m.left[:], m.left[monoHop:])
	copy(m.right[:], m.right[monoHop:])
	m.used = 0
}

// Finish consumes the meter, padding the last overlapping windows.
// Ignore bands more than 60 dB below the full stereo reference.
func (m *MonoMeter) Finish() (out MonoBands) {
	clear(m.left[monoHop+m.used:])
	clear(m.right[monoHop+m.used:])
	if m.used > 0 {
		m.window()
		clear(m.left[monoHop:])
		clear(m.right[monoHop:])
	}
	m.window()
	var total float64
	for _, v := range m.stereo {
		total += v
	}
	for i, v := range m.stereo {
		out[i].Low, out[i].High = monoEdges[i], monoEdges[i+1]
		if v > 0 && v >= total*1e-6 {
			out[i].DB = new(10 * math.Log10(min(1, m.mono[i]/v)))
		}
	}
	return
}
