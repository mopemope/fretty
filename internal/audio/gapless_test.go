package audio

import (
	"bytes"
	"encoding/binary"
	"encoding/json/v2"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// Benchmark-only overlap workload: both routes perform all PCM conversions
// and meter updates. There is no stream, UI thread or device scheduling.
type overlap struct {
	a, b          *route
	in, out, temp []byte
	pos           int
}

func (o *overlap) process(n int) bool {
	size := 8 * n
	out, temp := o.out[:size], o.temp[:size]
	ok, mute := o.a.process(out, o.in[:size], uint32(n))
	if !ok || mute {
		clear(out)
		return false
	}
	ok, mute = o.b.process(temp, o.in[:size], uint32(n))
	if !ok || mute {
		clear(out)
		return false
	}
	o.mix(size)
	return true
}

func (o *overlap) mix(size int) {
	out, temp := o.out, o.temp
	le := binary.NativeEndian
	for i := 0; i < size; i += 8 {
		o.pos = min(overlapSamples, o.pos+1)
		t := float64(o.pos) / overlapSamples
		for _, offset := range [2]int{i, i + 4} {
			a := math.Float32frombits(le.Uint32(out[offset:]))
			b := math.Float32frombits(le.Uint32(temp[offset:]))
			y := float32(float64(a)*(1-t) + float64(b)*t)
			le.PutUint32(out[offset:], math.Float32bits(y))
		}
	}
	// Finish at unity on B, then reverse at the next block boundary.
	if o.pos == overlapSamples {
		o.pos = 0
		o.a, o.b = o.b, o.a
	}
}

func overlapFixture(t testing.TB, a, b *dsp.Mono, n int) *overlap {
	routeFor := func(m *dsp.Mono) *route {
		r, err := newRoute(2, 0, n, m)
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		return r
	}
	x := make([]float32, 2*n)
	for i := range n {
		x[2*i] = float32(.25 * math.Sin(2*math.Pi*float64(i)/64))
	}
	return &overlap{a: routeFor(a), b: routeFor(b), in: pcm(x...), out: make([]byte, n*8), temp: make([]byte, n*8)}
}

// A deterministic compute load, not a capture or an A2 compatibility test.
// Each layer has a 3-tap convolution with bias, a condition mixin and a
// 1x1 residual convolution with bias. Input and head each use C weights.
func budgetWaveNet(t testing.TB, c int) string {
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
	path := filepath.Join(t.TempDir(), "load.nam")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

type overlapCase struct {
	name                                string
	width, taps                         int
	twoNAM, stereo, split, merge, mixer bool
}

var overlapCases = []overlapCase{
	{name: "FX", taps: 256},
	{name: "Wave8", width: 8, taps: 256},
	{name: "TwoWave8", width: 8, taps: 256, twoNAM: true},
	{name: "Wave16", width: 16, taps: 256},
	{name: "LongIR", taps: 4096},
	{name: "Wave8LongIR", width: 8, taps: 4096},
	{name: "Stereo", taps: 256, stereo: true},
	{name: "Split", split: true},
	{name: "Merge", split: true, merge: true},
	{name: "Mixer", split: true, merge: true, mixer: true},
}

func (tc overlapCase) rig(t testing.TB) dsp.Rig {
	if tc.split {
		spec := splitRig(t)
		if tc.mixer {
			spec.Mixer = &dsp.Mixer{Balance: 10, Left: dsp.Lane{Pan: -75, DelaySamples: 9}, Right: dsp.Lane{Pan: 50, Invert: true, DelaySamples: 17}}
		}
		if tc.merge {
			ir := testIRRig(t, 256, []float32{1, -.5}).Blocks[1]
			ir.ID, ir.Branch = "post-ir", "post"
			nam := spec.Blocks[0]
			nam.ID, nam.Branch = "post-nam", "post"
			spec.Blocks = append(spec.Blocks, ir, nam)
		}
		enableEffects(&spec)
		return spec
	}
	gains := []float32{1}
	if tc.stereo {
		gains = append(gains, -.5)
	}
	spec := testIRRig(t, tc.taps, gains)
	if tc.width > 0 {
		spec.Blocks[0].File = budgetWaveNet(t, tc.width)
	}
	if tc.twoNAM {
		second := spec.Blocks[0]
		second.ID = "second"
		spec.Blocks = slices.Insert(spec.Blocks, 1, second)
	}
	enableEffects(&spec)
	return spec
}

// Regular CI does not execute benchmarks. Exercise each generated model
// and verify that different gain settings produce distinct, nonzero data.
func TestOverlapFixtures(t *testing.T) {
	for _, tc := range overlapCases {
		t.Run(tc.name, func(t *testing.T) {
			spec := tc.rig(t)
			a, b := prepared(t, spec), prepared(t, spec)
			b.SetGains(-3, -6)
			o := overlapFixture(t, a, b, 128)
			if !o.process(128) {
				t.Fatal("route fault")
			}
			silence := make([]byte, len(o.out))
			if bytes.Equal(o.out, silence) || bytes.Equal(o.temp, silence) || bytes.Equal(o.out, o.temp) {
				t.Fatal("silent or identical mixed and candidate buffers")
			}
		})
	}
}

func BenchmarkSwitchGapless(b *testing.B) {
	for _, tc := range overlapCases {
		b.Run(tc.name, func(b *testing.B) {
			spec := tc.rig(b)
			for _, n := range []int{64, 128, 256, 512} {
				for _, dual := range []bool{false, true} {
					label := "single"
					if dual {
						label = "dual"
					}
					b.Run(fmt.Sprintf("%d/%s", n, label), func(b *testing.B) {
						benchmarkOverlap(b, spec, n, dual)
					})
				}
			}
		})
	}
}

func benchmarkOverlap(b *testing.B, spec dsp.Rig, n int, dual bool) {
	reportOverlap(b, n, measureOverlap(b, spec, n, dual))
}

func reportOverlap(b *testing.B, n int, samples []time.Duration) {
	period := time.Second * time.Duration(n) / 48000
	p99, peak, over := overlapStats(samples, period)
	b.ReportMetric(float64(p99), "ns/p99")
	b.ReportMetric(float64(peak), "ns/max")
	b.ReportMetric(100*float64(p99)/float64(period), "pct-period/p99")
	b.ReportMetric(float64(over), "overruns")
}

func measureOverlap(b *testing.B, spec dsp.Rig, n int, dual bool) []time.Duration {
	a, next := prepared(b, spec), prepared(b, spec)
	next.SetGains(-3, -6)
	o := overlapFixture(b, a, next, n)
	run := func() bool {
		if dual {
			return o.process(n)
		}
		ok, mute := o.a.process(o.out, o.in, uint32(n))
		return ok && !mute
	}
	return measureBlocks(b, run)
}

func measureBlocks(b *testing.B, run func() bool) []time.Duration {
	for range 32 {
		if !run() {
			b.Fatal("warmup")
		}
	}
	// Use b.N so all statistics cover exactly the same blocks even
	// when the benchmark runner chooses more than 1000 iterations.
	samples := make([]time.Duration, b.N)
	b.ReportAllocs()
	b.ResetTimer()
	for i := range samples {
		start := time.Now()
		if !run() {
			b.Fatal("fault or mute")
		}
		samples[i] = time.Since(start)
	}
	b.StopTimer()
	return samples
}

// Nearest rank p99, with the deadline counted as met at equality.
func overlapStats(samples []time.Duration, period time.Duration) (time.Duration, time.Duration, int) {
	slices.Sort(samples)
	n := len(samples)
	over := 0
	for _, elapsed := range samples {
		if elapsed > period {
			over++
		}
	}
	return samples[n-1-n/100], samples[n-1], over
}

func TestOverlapStats(t *testing.T) {
	samples := make([]time.Duration, 2000)
	for i := range samples {
		samples[i] = time.Duration(len(samples) - i)
	}
	p99, peak, over := overlapStats(samples, 1980)
	if p99 != 1980 || peak != 2000 || over != 20 {
		t.Fatal(p99, peak, over)
	}
}

func TestOverlapMix(t *testing.T) {
	// Use signed delta IRs to isolate the transition from NAM history.
	for _, gain := range []float32{1, -1} {
		makeIR := func(g float32) *dsp.Mono {
			spec := testRig(t, 1, g)
			spec.Blocks = spec.Blocks[1:]
			return prepared(t, spec)
		}
		a, b := makeIR(1), makeIR(gain)
		o := overlapFixture(t, a, b, 512)
		for i := 0; i < len(o.in); i += 8 {
			binary.NativeEndian.PutUint32(o.in[i:], math.Float32bits(.25))
		}
		elapsed := 0
		for _, n := range []int{1, 17, 64, 128, 256, 512, 3} {
			reverse := elapsed >= overlapSamples
			if !o.process(n) {
				t.Fatal("unexpected mute")
			}
			for i := range n {
				elapsed++
				// Block 6 crosses the end. Its tail must stay on B. Only the
				// final short block begins the reverse transition.
				weight := min(elapsed, overlapSamples)
				if reverse {
					weight = overlapSamples - i - 1
				}
				want := .25 * (1 + (gain-1)*float32(weight)/overlapSamples)
				l := binary.NativeEndian.Uint32(o.out[8*i:])
				r := binary.NativeEndian.Uint32(o.out[8*i+4:])
				if l != r || !(math.Abs(float64(math.Float32frombits(l)-want)) < 1e-7) {
					t.Fatalf("sample %d: L/R %x/%x want %g", elapsed, l, r, want)
				}
			}
		}
	}
}

func TestOverlapStereoMix(t *testing.T) {
	a := prepared(t, stereoRig(t, 1, -1))
	b := prepared(t, stereoRig(t, -1, 2))
	o := overlapFixture(t, a, b, 1)
	o.in = pcm(.25, 0)
	o.pos = overlapSamples/2 - 1
	if !o.process(1) || !bytes.Equal(o.out, pcm(0, .125)) {
		t.Fatalf("midpoint L/R = %x", o.out)
	}
}

func TestOverlapSafety(t *testing.T) {
	o := overlapFixture(t, effectsRig(t), effectsRig(t), 128)
	if got := testing.AllocsPerRun(100, func() {
		if !o.process(128) {
			t.Fatal("route fault")
		}
	}); got != 0 {
		t.Fatal(got)
	}
	for _, r := range []*route{o.a, o.b} {
		r.active.Load().SetMuted(true)
		if o.process(128) || !bytes.Equal(o.out, make([]byte, len(o.out))) {
			t.Fatal("mute did not silence both channels")
		}
		r.active.Load().SetMuted(false)
	}
	o.b.stopped.Store(true)
	if o.process(128) || !bytes.Equal(o.out, make([]byte, len(o.out))) {
		t.Fatal("stop did not silence both channels")
	}
}
