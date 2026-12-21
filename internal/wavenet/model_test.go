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
	for _, size := range []int{1, 7, 8, 9, 15, 16, 17, 63, 64, 128, 255, 256, 257, 512, len(input)} {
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
