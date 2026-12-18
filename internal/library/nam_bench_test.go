package library

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func BenchmarkScanNAM(b *testing.B) {
	b.Run("first", func(b *testing.B) { benchmarkNAMScan(b, false) })
	b.Run("rescan", func(b *testing.B) { benchmarkNAMScan(b, true) })
}

func benchmarkNAMScan(b *testing.B, warm bool) {
	dir := b.TempDir()
	data := catalogWave16(b)
	for i := range 128 {
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("amp-%03d.nam", i)), data, 0600); err != nil {
			b.Fatal(err)
		}
	}
	var cache NAMCache
	if warm {
		_, next, err := cache.Scan(b.Context(), dir)
		if err != nil {
			b.Fatal(err)
		}
		cache = next
	}
	b.SetBytes(int64(len(data) * 128))
	b.ReportAllocs()
	for b.Loop() {
		c, next, err := cache.Scan(b.Context(), dir)
		if warm {
			cache = next
		}
		if err != nil || len(c.Entries) != 128 {
			b.Fatal("incomplete catalog", err)
		}
	}
}

// Synthetic ten-layer WaveNet following the audio budget fixture.
func catalogWave16(t testing.TB) []byte {
	const c = 16
	dilations := []int{1, 2, 4, 8, 16, 32, 64, 128, 256, 512}
	weights := make([]float32, 2*c+len(dilations)*(4*c*c+3*c)+1)
	for i := range weights {
		weights[i] = float32(.05 * math.Sin(float64(i+1)))
	}
	weights[len(weights)-1] = .35
	data, err := json.Marshal(map[string]any{
		"version": "0.5.4", "architecture": "WaveNet", "sample_rate": 48000,
		"config": map[string]any{"layers": []any{map[string]any{
			"input_size": 1, "condition_size": 1, "head_size": 1, "channels": c, "kernel_size": 3,
			"dilations": dilations, "activation": "Fasttanh", "gated": false, "head_bias": false,
		}}, "head": nil, "head_scale": .35}, "weights": weights,
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}
