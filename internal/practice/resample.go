package practice

import (
	"context"
	"math"
	"sync"
)

const (
	up   = 160
	down = 147
	taps = 64
)

// 44.1 -> 48 kHz. A centered Blackman-windowed sinc with a transition
// band near input Nyquist. Normalize each fractional phase for unity DC.
var interpolation = sync.OnceValue(func() *[up][taps]float64 {
	table := new([up][taps]float64)
	for phase := range table {
		row := &table[phase]
		var sum float64
		for j := range row {
			x := math.Pi * (float64(j-taps/2+1) - float64(phase)/up)
			v := .96
			if x != 0 {
				v = math.Sin(.96*x) / x
			}
			w := x / (taps / 2)
			row[j] = v * (.42 + .5*math.Cos(w) + .08*math.Cos(2*w))
			sum += row[j]
		}
		for j := range row {
			row[j] /= sum
		}
	}
	return table
})

// Only called on the decode worker. Both channels use the same exact
// integer clock. Extend the endpoint samples instead of delaying frame zero.
func resample44100(ctx context.Context, src []float32) ([]float32, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	table := interpolation()
	dst := make([]float32, (int64(len(src))*up+down/2)/down)
	start, phase := 1-taps/2, 0
	for i := range dst {
		if i > 0 && i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		row := &table[phase]
		var sum float64
		if start >= 0 && start+taps <= len(src) {
			for j, v := range src[start : start+taps] {
				sum += float64(v) * row[j]
			}
		} else {
			for j, w := range row {
				sum += float64(src[max(0, min(start+j, len(src)-1))]) * w
			}
		}
		dst[i] = float32(max(-1, min(1, sum)))
		phase += down
		if phase >= up {
			start++
			phase -= up
		}
	}
	return dst, nil
}
