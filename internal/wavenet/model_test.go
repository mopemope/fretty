package wavenet

import (
	"encoding/json/v2"
	"math"
	"slices"
	"testing"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
)

// A two-stack model exercises different input/head widths, bias on both
// heads, a non-power-of-two dilation and a scale that differs from config.
func twoStacks(t *testing.T) []byte {
	t.Helper()
	weights := make([]float32, 8+3*(4*8*8+3*8)+8*4+4+8*4+2*(4*4*4+3*4)+4+1+1)
	for i := range weights {
		weights[i] = float32(.14 * math.Sin(1.37*float64(i+1)))
	}
	weights[len(weights)-1] = .37
	data, err := json.Marshal(map[string]any{
		"version": "0.5.4", "architecture": "WaveNet", "sample_rate": 48000,
		"config": map[string]any{"layers": []stackConfig{
			{Input: 1, Condition: 1, Head: 4, Channels: 8, Kernel: 3, Dilations: []int{1, 7, 2051}, Activation: "Tanh", HeadBias: true},
			{Input: 8, Condition: 1, Head: 1, Channels: 4, Kernel: 3, Dilations: []int{3, 16}, Activation: "Fasttanh", HeadBias: true},
		}, "head": nil, "head_scale": .01},
		"weights": weights,
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestStackedWaveNet(t *testing.T) {
	data := twoStacks(t)
	f, err := nam.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	plan := Parse(data)
	if mac4 == nil {
		if plan != nil {
			t.Fatal("selected SIMD without a kernel")
		}
		return
	}
	if plan == nil {
		t.Fatal("expected SIMD")
	}
	ref, err := f.New()
	if err != nil {
		t.Fatal(err)
	}
	input := make([]float32, 9233)
	for i := range input[:7000] {
		input[i] = float32(.25 * math.Sin(.0001*float64(i*i)))
	}
	// Exercise both signs of the activation beyond its near-linear region.
	input[0], input[2047] = 64, -64
	want := make([]float32, len(input))
	ref.Process(input, want)
	for _, size := range []int{1, 7, 8, 9, 15, 16, 17, 63, 64, 127, 128, 129, 255, 256, 257, 512, len(input)} {
		m := plan.New()
		got := slices.Clone(input)
		m.Process(nil, nil)
		for i := 0; i < len(input); i += size {
			end := min(i+size, len(input))
			dst := got[i:end:end]
			src := input[i:end:end]
			if i/size%2 == 0 {
				src = dst
			}
			m.Process(src, dst)
		}
		for i, x := range got {
			if !(math.Abs(float64(x)) <= math.MaxFloat32) || math.Float32bits(x) != math.Float32bits(want[i]) {
				t.Fatalf("frames=%d sample=%d got=%g want=%g", size, i, x, want[i])
			}
		}
	}
	m := plan.New()
	if allocs := testing.AllocsPerRun(100, func() { m.Process(input[:257], want[:257]) }); allocs != 0 {
		t.Fatalf("allocs/op=%g", allocs)
	}
}

// Check each tap independently of SIMD. Use a distinct ramp per channel
// so that a stale window or a copy into the adjacent row is visible.
func TestTapHistory(t *testing.T) {
	const channels = 2
	var x [channels]row
	var taps [3 * channels]*row
	sizes := [...]int{chunk, 1, chunk - 1, 17, 64, chunk, 3}
	sample := func(ch, i int) float32 {
		if i < 0 {
			return 0
		}
		return float32(1 + channels*i + ch)
	}
	for _, d := range []int{1, 7, 63, 64, 65, 127, 128, 129, 256, 512, 2051, 16384} {
		h := newTapHistory(channels, d, 2*d+1)
		for start, j := 0, 0; start < 6*d+8*chunk; j++ {
			n := sizes[j%len(sizes)]
			for ch := range x {
				for i := range n {
					x[ch][i] = sample(ch, start+i)
				}
			}
			h.stage(x[:], taps[:], n)
			for k, tap := range taps {
				delay := (2 - k/channels) * d
				for i, got := range tap[:n] {
					want := sample(k%channels, start+i-delay)
					if got != want {
						t.Fatalf("d=%d tap=%d frame=%d got=%g want=%g", d, k, start+i, got, want)
					}
				}
			}
			start += n
		}
	}
}

// The Wave16 fixture settles for 2047 frames. A partial final warmup
// must not leave the long taps straddling the ring end during playback.
func TestAlignedTapHistory(t *testing.T) {
	const warm = 2047
	var input [1]row
	var taps [3]*row
	for _, d := range []int{128, 256, 512} {
		h := newTapHistory(1, d, warm)
		for left := warm; left > 0; left -= chunk {
			h.stage(input[:], taps[:], min(left, chunk))
		}
		for i := range input[0] {
			input[0][i] = 1
		}
		for start := 0; start < 2*h.cycle; start += chunk {
			h.stage(input[:], taps[:], chunk)
		}
		if slices.Contains(h.data[h.cycle:], float32(1)) {
			t.Fatalf("d=%d used wrap scratch for aligned blocks", d)
		}
		clear(input[0][:])
	}
}
