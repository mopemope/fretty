package wavenet

import (
	"encoding/json/v2"
	"math"
	"math/rand/v2"
	"testing"
)

// Exercise both exact kernels in ordinary CI, without the optional C engine.
func a2Fixture(t testing.TB, channels, count int) ([]byte, []float32) {
	t.Helper()
	kernels, dilations := A2Layout()
	layer := map[string]any{
		"input_size": 1, "condition_size": 1, "channels": channels,
		"kernel_sizes": kernels, "dilations": dilations, "gating_mode": "none",
		"activation": map[string]any{"type": "LeakyReLU", "negative_slope": .01},
		"head":       map[string]any{"out_channels": 1, "kernel_size": 16, "bias": true},
	}
	rng := rand.New(rand.NewPCG(42, uint64(channels)))
	w := make([]float32, count)
	for i := range w {
		w[i] = .12 * (2*rng.Float32() - 1)
	}
	w[len(w)-1] = .0125
	data, err := json.Marshal(map[string]any{
		"version": "0.7.0", "architecture": "WaveNet", "sample_rate": 48000,
		"config":  map[string]any{"layers": []any{layer}, "head": nil, "head_scale": .012500001},
		"weights": w,
	})
	if err != nil {
		t.Fatal(err)
	}
	return data, w
}

func TestA2FullPlan(t *testing.T) {
	checkA2Plan(t, 8, 12146)
}

func TestA2LitePlan(t *testing.T) {
	checkA2Plan(t, 3, 1871)
}

func TestA2LitePadding(t *testing.T) {
	data, w := a2Fixture(t, 3, 1871)
	if A2Plan(4, w) != nil || A2Plan(8, w) != nil {
		t.Fatal("accepted a Lite weight count for a different width")
	}
	if leakyReLU == nil {
		return
	}
	// Poison the unused fourth output. Even a zero weight would propagate
	// NaN if a padded row became an input to a later dot product.
	plan := A2Plan(3, w)
	s := &plan.stacks[0]
	s.input.bias[3] = float32(math.NaN())
	for _, layer := range s.layers {
		layer.conv.bias[3] = float32(math.NaN())
		layer.residual.bias[3] = float32(math.NaN())
	}
	checkStackPlan(t, data, plan, 9233, []int{17, 128, 257})
}

func checkA2Plan(t *testing.T, channels, count int) {
	t.Helper()
	data, w := a2Fixture(t, channels, count)
	if A2Plan(channels, w[:len(w)-1]) != nil || A2Plan(channels, append(w, 0)) != nil {
		t.Fatal("accepted invalid weight count")
	}
	plan := A2Plan(channels, w)
	if leakyReLU == nil {
		if plan != nil {
			t.Fatal("selected unsupported A2 kernel")
		}
		return
	}
	checkStackPlan(t, data, plan, 9233, []int{1, 17, 64, 127, 128, 129, 257, 512, 9233})
}

func BenchmarkA2Full128(b *testing.B) {
	benchmarkA2(b, 8, 12146)
}

func BenchmarkA2Lite128(b *testing.B) {
	benchmarkA2(b, 3, 1871)
}

func benchmarkA2(b *testing.B, channels, count int) {
	data, w := a2Fixture(b, channels, count)
	if leakyReLU == nil {
		b.Skip("requires AVX2 and non-fused Go dot products")
	}
	benchmarkPlan128(b, data, A2Plan(channels, w))
}
