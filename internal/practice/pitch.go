package practice

import (
	"context"
	"math"
	"sync"
)

const MaxShift = 6

func (s Settings) CanTranspose() bool {
	return s.Loop && s.B-s.A <= 30*Rate
}

// Keep at most one stereo excerpt (11 MiB) per source. Only preparation
// workers touch this cache. Active plans retain their immutable excerpt.
type pitchCache struct {
	sync.Mutex
	a, b, shift int
	track       *Track
}

// Stretch first, then resample both channels at exactly the same instants.
// The new track has the original loop length, so speed ramps, count-in,
// tapers and transport continue to use the original timeline.
func (t *Track) transpose(ctx context.Context, a, b, shift int) (*Track, error) {
	c := &t.pitch
	c.Lock()
	defer c.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if c.track != nil && c.a == a && c.b == b && c.shift == shift {
		return c.track, nil
	}
	n := b - a
	length := int(math.Round(float64(n) * math.Exp2(float64(shift)/12)))
	v, err := t.stretch(ctx, a, b, 0, length)
	if err != nil {
		return nil, err
	}
	ratio := float64(length) / float64(n)
	kernel := pitchKernel(min(1, 1/ratio))
	out := &Track{left: make([]float32, n), right: make([]float32, n)}
	// A small rolling buffer avoids rendering a second full stereo excerpt.
	var l, r [32]float32
	next := 0
	for i := range n {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		pos := float64(i) * ratio
		j := int(pos)
		phase := int((pos - float64(j)) * float64(len(kernel)))
		for next <= j+8 {
			l[next%32], r[next%32] = t.stereo(&v, min(next, length-1))
			next++
		}
		var left, right float32
		for k, w := range kernel[phase] {
			slot := max(0, j-7+k) % 32
			left += l[slot] * w
			right += r[slot] * w
		}
		out.left[i], out.right[i] = left, right
	}
	c.a, c.b, c.shift, c.track = a, b, shift, out
	return out, nil
}

// Windowed sinc with a lower cutoff when pitching upward.
func pitchKernel(cutoff float64) (kernel [256][16]float32) {
	for p := range kernel {
		var sum float32
		for k := range kernel[p] {
			x := float64(k-7) - float64(p)/float64(len(kernel))
			z := math.Pi * cutoff * x
			weight := 1.0
			if z != 0 {
				weight = math.Sin(z) / z
			}
			kernel[p][k] = float32(weight * (1 + math.Cos(math.Pi*x/8)))
			sum += kernel[p][k]
		}
		for k := range kernel[p] {
			kernel[p][k] /= sum
		}
	}
	return
}
