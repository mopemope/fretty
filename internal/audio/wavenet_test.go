package audio

import (
	"fmt"
	"math"
	"os"
	"testing"
	"time"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
)

func waveModel(t testing.TB, data []byte) *nam.Model {
	t.Helper()
	file, err := nam.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	m, err := file.New()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func waveData(t testing.TB, width int) []byte {
	t.Helper()
	data, err := os.ReadFile(budgetWaveNet(t, width))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func BenchmarkWaveNet(b *testing.B) {
	for _, width := range []int{8, 16} {
		data := waveData(b, width)
		for _, frames := range []int{64, 128, 256, 512} {
			b.Run(fmt.Sprintf("Wave%d/%d", width, frames), func(b *testing.B) {
				benchmarkInference(b, frames, waveModel(b, data).Process)
			})
		}
	}
}

// Time a single prewarmed model without routing, oversampling, IR or effects.
func benchmarkInference(b *testing.B, frames int, process func([]float32, []float32)) {
	in, out := make([]float32, frames), make([]float32, frames)
	for i := range in {
		in[i] = float32(.25 * math.Sin(2*math.Pi*float64(i)/64))
	}
	for range 32 {
		process(in, out)
	}
	var peak float64
	for _, x := range out {
		peak = max(peak, math.Abs(float64(x)))
	}
	if !(peak > 0 && peak <= math.MaxFloat32) {
		b.Fatal("invalid warmup", peak)
	}
	samples := make([]time.Duration, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range samples {
		start := time.Now()
		process(in, out)
		samples[i] = time.Since(start)
	}
	b.StopTimer()
	period := time.Second * time.Duration(frames) / 48000
	p99, worst, over := overlapStats(samples, period)
	b.ReportMetric(float64(p99), "ns/p99")
	b.ReportMetric(float64(worst), "ns/max")
	b.ReportMetric(float64(over), "overruns")
	b.ReportMetric(100*float64(p99)/float64(period), "pct-period/p99")
}
