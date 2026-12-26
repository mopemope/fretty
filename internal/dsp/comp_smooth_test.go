package dsp

import (
	"bytes"
	"encoding/json/v2"
	"math"
	"slices"
	"testing"
)

func TestCompressorSmoothBass(t *testing.T) {
	c := Compressor{Enabled: true, Threshold: -16, Ratio: 5, Attack: 3, Release: 60}
	b, err := json.Marshal(c)
	if err != nil || bytes.Contains(b, []byte("smooth")) {
		t.Fatal(string(b), err)
	}
	render := func() (float64, float64) {
		var s fxState
		x := make([]float32, 96000)
		for i := range x {
			x[i] = float32(linear(-6) * math.Sin(2*math.Pi*float64(82*i)/48000))
		}
		s.compress(x, true, c.compile())
		amp := func(h int) float64 {
			var a, b float64
			for i, v := range x[48000:] {
				sn, cs := math.Sincos(2 * math.Pi * float64(h*82*i) / 48000)
				a += float64(v) * sn
				b += float64(v) * cs
			}
			return math.Hypot(a, b)
		}
		return amp(1), amp(3) / amp(1)
	}
	a, h := render()
	if err := json.Unmarshal([]byte(`{"smooth":true}`), &c); err != nil {
		t.Fatal(err)
	}
	bass, third := render()
	// Halve the 3rd harmonic while retaining the fundamental within 0.1 dB.
	if third > h*.5 || math.Abs(20*math.Log10(bass/a)) > .1 {
		t.Fatal(a, bass, h, third)
	}
	var s fxState
	x := make([]float32, 481)
	x[0], x[480] = .5, .01
	s.compress(x, true, c.compile())
	if x[480] < .01*float32(linear(-.1)) {
		t.Fatal("transient held", x[480])
	}
}

func TestCompressorSmoothEdit(t *testing.T) {
	render := func(n int) []float32 {
		x := tone(4096)
		var s fxState
		s.live = true
		c := Compressor{Enabled: true, Threshold: -24, Ratio: 6, Attack: 2, Release: 40}
		at := 0
		for _, end := range []int{2048, 2090, 2222, 3500, len(x)} {
			for b := range slices.Chunk(x[at:end], n) {
				s.compress(b, true, c.compile())
			}
			at = end
			c.Smooth = !c.Smooth
		}
		return x
	}
	if !slices.Equal(render(4096), render(23)) {
		t.Fatal("smooth edit depends on block size")
	}
}
