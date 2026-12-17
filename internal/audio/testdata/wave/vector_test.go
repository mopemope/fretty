package audio

import (
	"fmt"
	"math"
	"simd/archsimd"
	"testing"

	probe "github.com/mopemope/fretty.go/internal/audio/testdata/wave/probe"
)

func vectorModel(t testing.TB, data []byte) *probe.Model {
	t.Helper()
	if !archsimd.X86.AVX2() {
		t.Fatal("AVX2 required for this experiment")
	}
	file, err := probe.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	m, err := file.New()
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestWaveVector(t *testing.T) {
	input := make([]float32, 9233)
	for i := range input[:7000] {
		input[i] = float32(.25 * math.Sin(.0001*float64(i*i)))
	}
	for _, width := range []int{8, 16} {
		data := waveData(t, width)
		want := make([]float32, len(input))
		waveModel(t, data).Process(input, want)
		// Process splits at 256. A 257-frame block repeatedly switches
		// from vector to scalar and back with live convolution history.
		for _, size := range []int{1, 8, 17, 63, 64, 65, 128, 255, 256, 257, 512, len(input)} {
			m := vectorModel(t, data)
			got := make([]float32, len(input))
			for i := 0; i < len(input); i += size {
				end := min(i+size, len(input))
				src, dst := input[i:end], got[i:end]
				if (i/size)%2 == 0 {
					copy(dst, src)
					src = dst
				}
				m.Process(src, dst)
			}
			for i, x := range got {
				if !(math.Abs(float64(x)) <= math.MaxFloat32) || math.Float32bits(x) != math.Float32bits(want[i]) {
					t.Fatalf("width=%d frames=%d sample=%d got=%g want=%g", width, size, i, x, want[i])
				}
			}
		}
	}
}

func BenchmarkWaveVector(b *testing.B) {
	for _, width := range []int{8, 16} {
		data := waveData(b, width)
		for _, frames := range []int{64, 128, 256, 512} {
			b.Run(fmt.Sprintf("Wave%d/%d", width, frames), func(b *testing.B) {
				benchmarkInference(b, frames, vectorModel(b, data).Process)
			})
		}
	}
}
