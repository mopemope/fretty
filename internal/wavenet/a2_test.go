package wavenet

import (
	"encoding/json/v2"
	"math/rand/v2"
	"testing"
)

// Exercise the exact Full kernel in ordinary CI, without the optional C engine.
func fullFixture(t testing.TB) ([]byte, []float32) {
	t.Helper()
	kernels, dilations := A2Layout()
	layer := map[string]any{
		"input_size": 1, "condition_size": 1, "channels": 8,
		"kernel_sizes": kernels, "dilations": dilations, "gating_mode": "none",
		"activation": map[string]any{"type": "LeakyReLU", "negative_slope": .01},
		"head":       map[string]any{"out_channels": 1, "kernel_size": 16, "bias": true},
	}
	rng := rand.New(rand.NewPCG(42, 8))
	w := make([]float32, 12146)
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
	data, w := fullFixture(t)
	if A2FullPlan(w[:len(w)-1]) != nil || A2FullPlan(append(w, 0)) != nil {
		t.Fatal("accepted invalid weight count")
	}
	plan := A2FullPlan(w)
	if leakyReLU == nil {
		if plan != nil {
			t.Fatal("selected unsupported A2 kernel")
		}
		return
	}
	checkStackPlan(t, data, plan, 9233, []int{1, 17, 64, 127, 128, 129, 257, 512, 9233})
}

func BenchmarkA2Full128(b *testing.B) {
	data, w := fullFixture(b)
	if leakyReLU == nil {
		b.Skip("requires AVX2 and non-fused Go dot products")
	}
	benchmarkPlan128(b, data, A2FullPlan(w))
}
