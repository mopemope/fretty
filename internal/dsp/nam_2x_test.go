package dsp

import (
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"
)

// Offline only. The two models each advance exactly once per 48 kHz frame.
// Only the resampling FIRs and interleaved scratch run at 96 kHz.
type namProbe struct {
	even, odd     namProcessor
	up, down, cab *fir
	hi            [1024]float32
	phase         [512]float32
}

func halfBand() []float32 {
	// 97-tap Blackman-windowed half-band filter. Two 48-sample delays
	// at 96 kHz give a combined latency of 48 base-rate samples.
	h := make([]float32, 97)
	for i := range h {
		n := i - 48
		if n == 0 {
			h[i] = .5
		} else if n%2 != 0 {
			a := math.Pi * float64(n)
			h[i] = float32(math.Sin(a/2) / a * (.42 + .5*math.Cos(a/48) + .08*math.Cos(a/24)))
		}
	}
	return h
}

func newNAMProbe(t testing.TB, data []byte, doubled bool, ir []float32) *namProbe {
	t.Helper()
	load := func() namProcessor {
		m, err := NewNAM(data)
		if err != nil {
			t.Fatal(err)
		}
		return m.model
	}
	p := &namProbe{even: load(), cab: newFIR(ir)}
	if doubled {
		h := halfBand()
		p.odd, p.up, p.down = load(), newFIR(h), newFIR(h)
	}
	return p
}

func (p *namProbe) process(x []float32) {
	if p.odd == nil {
		p.even.Process(x, x)
	} else {
		h, y := p.hi[:2*len(x)], p.phase[:len(x)]
		for i, v := range x {
			h[2*i], h[2*i+1] = 2*v, 0
		}
		p.up.process(h)
		for i := range x {
			x[i], y[i] = h[2*i], h[2*i+1]
		}
		p.even.Process(x, x)
		p.odd.Process(y, y)
		for i, v := range x {
			h[2*i], h[2*i+1] = v, y[i]
		}
		p.down.process(h)
		for i := range x {
			x[i] = h[2*i]
		}
	}
	p.cab.process(x)
}

func probeData(t testing.TB) []byte {
	t.Helper()
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (p *namProbe) render(x []float32, sizes ...int) []float32 {
	y := slices.Clone(x)
	for i, j := 0, 0; i < len(y); j++ {
		end := min(i+sizes[j%len(sizes)], len(y))
		p.process(y[i:end])
		i = end
	}
	return y
}

func TestNAMProbeTiming(t *testing.T) {
	// The NAM and IR must each retain their delay in base-rate samples.
	data := []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":3,"bias":false},"weights":[0,0,1]}`)
	ir := make([]float32, 18)
	ir[17] = 1
	x := make([]float32, 512)
	x[0] = 1
	for _, doubled := range []bool{false, true} {
		y := newNAMProbe(t, data, doubled, ir).render(x, 17, 1, 64, 128)
		peak := slices.Index(y, slices.Max(y))
		want := 19
		if doubled {
			want += 48
		}
		var sum float64
		for _, v := range y {
			sum += float64(v)
		}
		if peak != want || math.Abs(sum-1) > 1e-4 {
			t.Fatalf("2x=%t peak=%d sum=%g", doubled, peak, sum)
		}
		t.Logf("2x=%t peak=%d sum=%g", doubled, peak, sum)
	}
}

func TestNAMProbeSplit(t *testing.T) {
	data := probeData(t)
	ir := []float32{1, -.5, .25}
	x := tone(9233)
	p := newNAMProbe(t, data, true, ir)
	y := p.render(x, 512)
	z := newNAMProbe(t, data, true, ir).render(x, 1, 64, 128, 256, 512, 7, 3)
	for i, v := range y {
		if !finite(v) || v != z[i] {
			t.Fatalf("sample %d: %g / %g", i, v, z[i])
		}
	}
	if n := testing.AllocsPerRun(100, func() { copy(y, x); p.process(y[:128]) }); n != 0 {
		t.Fatal(n)
	}
}

func TestNAMProbeAlias(t *testing.T) {
	data := probeData(t)
	amplitude := func(x []float32, hz float64) float64 {
		var re, im float64
		for i, v := range x {
			sn, cs := math.Sincos(2 * math.Pi * hz * float64(i) / 48000)
			re += cs * float64(v)
			im += sn * float64(v)
		}
		return 2 * math.Hypot(re, im) / float64(len(x))
	}
	// 80 ms integer-period windows. The third harmonic lies above the
	// original Nyquist frequency but below the 2x Nyquist frequency.
	for _, hz := range []float64{9375, 10375, 11625} {
		x := make([]float32, 3840+1024)
		for i := range x {
			x[i] = float32(.5 * math.Sin(2*math.Pi*hz*float64(i)/48000))
		}
		var levels, aliases [2]float64
		for j := range levels {
			y := newNAMProbe(t, data, j == 1, []float32{1}).render(x, 128)[1024:]
			levels[j] = amplitude(y, hz)
			aliases[j] = 20 * math.Log10(amplitude(y, 48000-3*hz)/levels[j])
		}
		delta := 20 * math.Log10(levels[1]/levels[0])
		t.Logf("%.0f Hz: folded third %.2f -> %.2f dBc, fundamental change %.3f dB", hz, aliases[0], aliases[1], delta)
		if !(math.Abs(delta) < 1 && aliases[1] < aliases[0]-20) {
			t.Error("fundamental or alias")
		}
	}
}

func BenchmarkNAMProbe(b *testing.B) {
	data := probeData(b)
	ir := make([]float32, 256)
	ir[0], ir[255] = .75, -.1
	for _, n := range []int{64, 128, 256, 512} {
		for _, factor := range []int{1, 2} {
			b.Run(fmt.Sprintf("%dx/%d", factor, n), func(b *testing.B) {
				p := newNAMProbe(b, data, factor == 2, ir)
				x, y := tone(n), make([]float32, n)
				run := func() { copy(y, x); p.process(y) }
				for range 32 {
					run()
				}
				times := make([]time.Duration, b.N)
				period := time.Second * time.Duration(n) / 48000
				b.ReportAllocs()
				b.ResetTimer()
				for i := range times {
					start := time.Now()
					run()
					times[i] = time.Since(start)
				}
				b.StopTimer()
				slices.Sort(times)
				p99 := times[b.N-1-b.N/100]
				count := 0
				for _, d := range times {
					if d > period {
						count++
					}
				}
				b.ReportMetric(float64(p99), "ns/p99")
				b.ReportMetric(float64(times[b.N-1]), "ns/max")
				b.ReportMetric(float64(count), "overruns")
				b.ReportMetric(100*float64(p99)/float64(period), "pct-period/p99")
			})
		}
	}
}
