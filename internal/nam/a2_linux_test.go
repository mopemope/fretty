//go:build cgo && (a2bench || a2simd)

package nam

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"math/rand/v2"
	"runtime"
	"slices"
	"testing"
	"time"

	gonam "github.com/meteuix/vst3go/v2/pkg/dsp/nam"
	"github.com/mopemope/fretty.go/internal/a2"
)

type a2Shape struct {
	name            string
	channels, count int
}

var shapes = []a2Shape{{"Lite", 3, 1871}, {"Full", 8, 12146}}

// Generate both the instrumented benchmark and dispatch tests from the same weights.
func (s a2Shape) data(t testing.TB) ([]byte, []float32) {
	t.Helper()
	rng := rand.New(rand.NewPCG(42, uint64(s.channels)))
	w := make([]float32, s.count)
	for i := range w {
		w[i] = .12 * (2*rng.Float32() - 1)
	}
	w[len(w)-1] = .01
	layer := map[string]any{
		"input_size": 1, "condition_size": 1, "channels": s.channels,
		"kernel_sizes": []int{6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 6, 15, 15, 6, 6, 6, 6, 6, 6, 6},
		"dilations":    []int{1, 3, 7, 17, 41, 101, 239, 1, 3, 7, 17, 41, 101, 239, 1, 13, 1, 3, 7, 17, 41, 101, 239},
		"activation":   map[string]any{"type": "LeakyReLU", "negative_slope": .01},
		"gating_mode":  "none",
		"head":         map[string]any{"out_channels": 1, "kernel_size": 16, "bias": true},
	}
	data, err := json.Marshal(map[string]any{"architecture": "WaveNet", "version": "0.7.0", "sample_rate": 48000, "weights": w,
		"config": map[string]any{"layers": []any{layer}, "head": nil, "head_scale": .01}})
	if err != nil {
		t.Fatal(err)
	}
	return data, w
}
func (s a2Shape) fixture(t testing.TB) (*gonam.File, []float32) {
	data, w := s.data(t)
	f, err := gonam.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	return f, w
}

type processA2 func(in, out []float32)

func (s a2Shape) engine(t testing.TB, simd bool) processA2 {
	t.Helper()
	f, w := s.fixture(t)
	if !simd {
		m, err := f.New()
		if err != nil {
			t.Fatal(err)
		}
		return m.Process
	}
	m := a2.New(s.channels, w)
	if m == nil {
		t.Fatal("A2 initialization failed")
	}
	t.Cleanup(m.Close)
	return m.Process
}

func TestA2(t *testing.T) {
	input := oracleInput(t)
	for _, s := range shapes {
		t.Run(s.name, func(t *testing.T) {
			_, w := s.fixture(t)
			if a2.New(s.channels, w[:len(w)-1]) != nil || a2.New(4, w) != nil {
				t.Fatal("invalid shape accepted")
			}
			m := a2.New(s.channels, w)
			if m == nil {
				t.Fatal("initialization")
			}
			defer m.Close()
			t.Log("ISA", m.ISA())
			if a2.Available() != (m.ISA() != "scalar") {
				t.Fatal("SIMD availability disagrees with engine")
			}
			m.Process(nil, nil)
			ref := make([]float32, len(input))
			for i := 0; i < len(input); i += 64 {
				end := min(i+64, len(input))
				m.Process(input[i:end], ref[i:end])
			}
			if slices.Max(ref)-slices.Min(ref) < 1e-6 {
				t.Fatal("degenerate fixture")
			}
			// Keep the old 64-frame partition as the reference. Vary the
			// in-place calls across both the old and new chunk boundaries
			// while a different stream advances the first instance.
			isolated := s.engine(t, true)
			interleaved := slices.Clone(input)
			noise := make([]float32, 65)
			sizes := [...]int{65, 255, 256, 257, 512, 513, 1}
			for i, call := 0, 0; i < len(input); call++ {
				m.Process(input[2500:2565], noise)
				end := min(i+sizes[call%len(sizes)], len(input))
				block := interleaved[i:end]
				isolated(block, block)
				i = end
			}
			for i, want := range ref {
				if math.Float32bits(interleaved[i]) != math.Float32bits(want) {
					t.Fatalf("in-place sample %d: got %g, want %g", i, interleaved[i], want)
				}
			}

			// Cross-engine agreement, not a replacement for a Core oracle.
			for _, simd := range []bool{false, true} {
				process := s.engine(t, simd)
				got := make([]float32, len(input))
				process(input, got)
				t.Logf("SIMD=%t vs SIMD/64", simd)
				compare(t, got, ref, limits{1e-5, 1e-6})
				noiseOut := make([]float32, 128)
				if allocs := testing.AllocsPerRun(10, func() { process(input[:128], noiseOut) }); allocs != 0 {
					t.Fatalf("SIMD=%t allocs/op=%g", simd, allocs)
				}
				for _, n := range []int{1, 17, 63, 64, 65, 128, 255, 256, 257, 512, 513} {
					run := s.engine(t, simd)
					// Check each call before the next block can overwrite a stray write.
					buf := make([]float32, n+2)
					for i := 0; i < len(input); i += n {
						end := min(i+n, len(input))
						block := buf[1 : 1+end-i]
						buf[0], buf[1+len(block)] = 42, -42
						run(input[i:end], block)
						if buf[0] != 42 || buf[1+len(block)] != -42 {
							t.Fatalf("output overrun simd=%t block=[%d:%d]", simd, i, end)
						}
						if !slices.Equal(got[i:end], block) {
							t.Fatalf("partition mismatch simd=%t block=[%d:%d]", simd, i, end)
						}
					}
				}
			}
		})
	}
}

func BenchmarkA2(b *testing.B) {
	if !a2.Available() {
		b.Fatal("SIMD unavailable")
	}
	for _, s := range shapes {
		for _, n := range []int{64, 128, 256, 512} {
			for _, impl := range []string{"Go", "SIMD"} {
				b.Run(fmt.Sprintf("%s/%d/%s", s.name, n, impl), func(b *testing.B) {
					process := s.engine(b, impl == "SIMD")
					input := oracleInput(b)
					input = append(input, input[:n]...)
					out := make([]float32, n)
					elapsed := make([]time.Duration, b.N)
					runtime.LockOSThread()
					defer runtime.UnlockOSThread()
					pos := 0
					run := func() {
						process(input[pos:pos+n], out)
						pos = (pos + n) % frames
					}
					for range 32 {
						run()
					}
					b.ReportAllocs()
					b.ResetTimer()
					start := a2.ThreadCPU()
					for i := range elapsed {
						before := time.Now()
						run()
						elapsed[i] = time.Since(before)
					}
					cpu := a2.ThreadCPU() - start
					b.StopTimer()
					if start < 0 || cpu <= 0 {
						b.Fatal("thread CPU clock unavailable")
					}
					over := 0
					for _, v := range elapsed {
						if v > time.Second*time.Duration(n)/48000 {
							over++
						}
					}
					b.ReportMetric(float64(over), "overruns")
					slices.Sort(elapsed)
					p99 := elapsed[b.N-1-b.N/100]
					b.ReportMetric(float64(cpu)/float64(b.N), "cpu-ns/op")
					b.ReportMetric(float64(p99), "ns/p99")
					b.ReportMetric(float64(p99)*48000*100/(1e9*float64(n)), "pct-period/p99")
					b.ReportMetric(float64(elapsed[b.N-1]), "ns/max")
				})
			}
		}
	}
}
