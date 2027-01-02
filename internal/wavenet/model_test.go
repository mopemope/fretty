package wavenet

import (
	"bytes"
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
	return stackData(t, []stackConfig{
		{Input: 1, Condition: 1, Head: 4, Channels: 8, Kernel: 3, Dilations: []int{1, 7, 2051}, Activation: "Tanh", HeadBias: true},
		{Input: 8, Condition: 1, Head: 1, Channels: 4, Kernel: 3, Dilations: []int{3, 16}, Activation: "Fasttanh", HeadBias: true},
	}, 8+3*(4*8*8+3*8)+8*4+4+8*4+2*(4*4*4+3*4)+4+1+1)
}

func stackData(t testing.TB, layers []stackConfig, count int) []byte {
	t.Helper()
	weights := make([]float32, count)
	for i := range weights {
		weights[i] = float32(.14 * math.Sin(1.37*float64(i+1)))
	}
	weights[len(weights)-1] = .37
	data, err := json.Marshal(map[string]any{
		"version": "0.5.4", "architecture": "WaveNet", "sample_rate": 48000,
		"config":  map[string]any{"layers": layers, "head": nil, "head_scale": .01},
		"weights": weights,
	})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestStackedWaveNet(t *testing.T) {
	checkStacks(t, twoStacks(t), 9233, []int{1, 7, 8, 9, 15, 16, 17, 31, 32, 33, 63, 64, 65, 95, 96, 97, 127, 128, 129, 255, 256, 257, 512, 9233})
}

// Synthetic weights, with the 6/6/15/6-tap stack geometry of an xSTD capture.
func xstdStacks(t testing.TB) []byte {
	t.Helper()
	wide := stackConfig{Input: 8, Condition: 1, Head: 8, Channels: 8, Kernel: 6, Dilations: []int{1, 3, 9, 27, 81, 243, 729}, Activation: "Tanh"}
	layers := []stackConfig{wide, wide, wide, wide}
	layers[0].Input = 1
	layers[2].Kernel, layers[2].Dilations = 15, []int{1, 16}
	layers[3].Head, layers[3].HeadBias = 1, true
	return stackData(t, layers, 12410)
}

func TestXSTDWaveNet(t *testing.T) {
	checkStacks(t, xstdStacks(t), 24001, []int{1, 17, 127, 128, 257, 24001})
}

func explicitDense(data []byte) []byte {
	return bytes.ReplaceAll(data, []byte(`"input_size":`), []byte(`"groups_input":1,"groups_input_mixin":1,"input_size":`))
}

func TestDenseGroups(t *testing.T) {
	data := explicitDense(xstdStacks(t))
	if bytes.Count(data, []byte(`"groups_input":1`)) != 4 {
		t.Fatal("missing explicit groups")
	}
	checkStacks(t, data, 24001, []int{1, 17, 128, 257, 513})
	for _, field := range []string{"groups_input", "groups_input_mixin"} {
		pattern := []byte(`"` + field + `":1`)
		for _, value := range []string{"null", "0", "2", "-1", "1.0", `"1"`, "true", "1," + string(pattern)} {
			other := bytes.Replace(data, pattern, []byte(`"`+field+`":`+value), 1)
			if Parse(other) != nil {
				t.Fatalf("accepted %s=%s", field, value)
			}
		}
	}
}

func TestDenseResidual(t *testing.T) {
	// Only the second stack spells out the default. Check each stack
	// independently, including the case where a later one is unsupported.
	data := twoStacks(t)
	field := []byte(`"head_size":1`)
	if bytes.Count(data, field) != 1 {
		t.Fatal("expected one final head")
	}
	withResidual := func(value string) []byte {
		return bytes.Replace(data, field, []byte(`"head_size":1,"layer1x1":`+value), 1)
	}
	checkStacks(t, withResidual(`{"groups": 1, "active": true}`), 9233, []int{1, 17, 128, 257, 513})
	for _, value := range []string{
		"null", "true", `{}`, `{"active":true}`, `{"groups":1}`,
		`{"active":false,"groups":1}`, `{"active":"true","groups":1}`,
		`{"active":true,"groups":2}`, `{"active":true,"groups":null}`,
		`{"active":true,"groups":1.0}`, `{"active":true,"groups":"1"}`,
		`{"active":true,"Groups":1}`, `{"active":true,"groups":1,"extra":0}`,
		`{"active":true,"groups":1,"groups":1}`,
	} {
		if Parse(withResidual(value)) != nil {
			t.Fatalf("accepted layer1x1=%s", value)
		}
	}
}

func TestConvolutionBounds(t *testing.T) {
	for _, tc := range []struct{ taps, dilation, count int }{
		{5, 1, 118},     // valid weight count, unsupported kernel
		{15, 5000, 278}, // history too long
		{6, 1, 133},     // missing weight
		{6, 1, 135},     // extra weight
	} {
		layer := stackConfig{Input: 1, Condition: 1, Head: 1, Channels: 4, Kernel: tc.taps, Dilations: []int{tc.dilation}, Activation: "Tanh", HeadBias: true}
		if Parse(stackData(t, []stackConfig{layer}, tc.count)) != nil {
			t.Fatalf("accepted %+v", tc)
		}
	}
}

func checkStacks(t *testing.T, data []byte, frames int, sizes []int) {
	t.Helper()
	f, err := nam.Parse(data)
	if err != nil {
		t.Fatal(err)
	}
	plan := Parse(data)
	if mac2 == nil {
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
	input := make([]float32, frames)
	for i := range input[:frames-2233] {
		input[i] = float32(.25 * math.Sin(.0001*float64(i*i)))
	}
	// Exercise both signs of the activation beyond its near-linear region.
	input[0], input[2047] = 64, -64
	want := make([]float32, len(input))
	ref.Process(input, want)
	for _, size := range sizes {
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

// Probe and playback can use the same plan at the same time. Exercise
// both short and ring histories while a second model is built and run.
func TestSharedPlan(t *testing.T) {
	if mac2 == nil {
		t.Skip("requires WaveNet AVX2")
	}
	data := twoStacks(t)
	plan := Parse(data)
	if plan == nil {
		t.Fatal("expected SIMD plan")
	}
	a := plan.New()
	input := make([]float32, 5000)
	for i := range input {
		input[i] = float32(math.Sin(.03 * float64(i)))
	}
	want := make([]float32, len(input))
	a.Process(input, want)
	done := make(chan *Model, 1)
	got := make([]float32, len(input))
	go func() {
		b := plan.New()
		b.Process(input, got)
		done <- b
	}()
	silence := make([]float32, len(input))
	a.Process(silence, silence)
	b := <-done
	if !slices.Equal(got, want) {
		t.Fatal("shared plan leaked history between models")
	}
	for i, stack := range a.stacks {
		for j, layer := range stack.layers {
			other := b.stacks[i].layers[j]
			if &layer.conv.weights[0] != &other.conv.weights[0] || &layer.residual.bias[0] != &other.residual.bias[0] {
				t.Fatal("duplicated coefficients")
			}
			if &layer.conv.rows[0] == &other.conv.rows[0] || &layer.history.data[0] == &other.history.data[0] {
				t.Fatal("shared mutable rows or history")
			}
		}
	}
}

// Check each tap independently of SIMD. Use a distinct ramp per channel
// so that a stale window or a copy into the adjacent row is visible.
func TestTapHistory(t *testing.T) {
	checkTapHistory(t, 3, []int{1, 2, 4, 7, 8, 16, 32, 63, 64, 65, 127, 128, 129, 256, 512, 2051, 16384})
	checkTapHistory(t, 6, []int{1, 3, 9, 25, 26, 27, 81, 243, 729})
	checkTapHistory(t, 15, []int{1, 9, 10, 16, 128})
}

func checkTapHistory(t *testing.T, width int, dilations []int) {
	t.Helper()
	const channels = 2
	var x [channels]inputRow
	taps := make([]*row, width*channels)
	sizes := [...]int{chunk, 1, chunk - 1, 17, 64, chunk, 3}
	sample := func(ch, i int) float32 {
		if i < 0 {
			return 0
		}
		return float32(1 + channels*i + ch)
	}
	for _, d := range dilations {
		span := (width - 1) * d
		h := newTapHistory(taps, x[:], d, span+1)
		for start, j := 0, 0; start < 3*span+8*chunk; j++ {
			n := sizes[j%len(sizes)]
			for ch := range x {
				// Other layers may have overwritten the whole shared row.
				for i := range x[ch] {
					x[ch][i] = -1
				}
				for i := range n {
					x[ch].current()[i] = sample(ch, start+i)
				}
			}
			h.stage(n)
			for ch := range x {
				if taps[(width-1)*channels+ch] != x[ch].current() {
					t.Fatalf("d=%d channel=%d current tap does not use the input row", d, ch)
				}
			}
			for k, tap := range taps {
				delay := (width - 1 - k/channels) * d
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
	var input [1]inputRow
	var taps [3]*row
	for _, d := range []int{128, 256, 512} {
		h := newTapHistory(taps[:], input[:], d, warm)
		for left := warm; left > 0; left -= chunk {
			h.stage(min(left, chunk))
		}
		for i := range input[0].current() {
			input[0].current()[i] = 1
		}
		for start := 0; start < 2*h.cycle; start += chunk {
			h.stage(chunk)
		}
		if slices.Contains(h.data[h.cycle:], float32(1)) {
			t.Fatalf("d=%d used wrap scratch for aligned blocks", d)
		}
		clear(input[0][:])
	}
}

// Check two pairs of nonadjacent destinations and a partial final tile.
// The kernel may pad the tile but must not write into any history prefix.
func TestResidualRows(t *testing.T) {
	if mac2 == nil {
		t.Skip("requires WaveNet AVX2")
	}
	var x [4]inputRow
	var src row
	dst := []*row{x[0].current(), x[1].current(), x[2].current(), x[3].current()}
	for i := range src {
		src[i] = float32(i + 1)
		for ch := range dst {
			dst[ch][i] = float32(ch + 1)
		}
	}
	weights := [][2]float32{{2, -1}, {-3, 4}}
	bias := []float32{1, 2, -1, -2}
	mac2(dst, []*row{&src}, weights, bias, chunk-1, true)
	for ch := range x {
		for i := range chunk - 1 {
			want := float32(ch+1) + bias[ch] + weights[ch/2][ch%2]*src[i]
			if got := dst[ch][i]; got != want {
				t.Fatalf("channel=%d frame=%d got=%g want=%g", ch, i, got, want)
			}
		}
		if *(*row)(x[ch][:chunk]) != (row{}) {
			t.Fatalf("overwrote history prefix of channel %d", ch)
		}
	}
}

// Include all four remainders, including the mono input and the trailing
// condition. Check weight offsets across output pairs and frame tiles.
func TestMatrixLastColumn(t *testing.T) {
	if mac2 == nil {
		t.Skip("requires WaveNet AVX2")
	}
	for _, width := range []int{4, 16, 64} {
		for _, cols := range []int{1, width, 3*width + 1, width + 2, width + 3} {
			src := rowPointers(make([]row, cols))
			dst := rowPointers(make([]row, width))
			weights := make([][2]float32, (width/2)*cols)
			for ch := range dst {
				weights[(ch/2+1)*cols-1][ch%2] = float32(ch + 1)
			}
			for i := range chunk {
				src[cols-1][i] = float32(i + 1)
			}
			mac2(dst, src, weights, make([]float32, width), chunk, false)
			for ch, out := range dst {
				for i, got := range out {
					if want := float32((ch + 1) * (i + 1)); got != want {
						t.Fatalf("width=%d cols=%d ch=%d frame=%d got=%g want=%g", width, cols, ch, i, got, want)
					}
				}
			}
		}
	}
}

// Measure steady-state inference only, excluding parsing and prewarming.
func BenchmarkXSTD128(b *testing.B) {
	data := explicitDense(xstdStacks(b))
	var in, out [128]float32
	for i := range in {
		in[i] = float32(.25 * math.Sin(.18*float64(i)))
	}
	b.Run("Go", func(b *testing.B) {
		f, err := nam.Parse(data)
		if err != nil {
			b.Fatal(err)
		}
		m, err := f.New()
		if err != nil {
			b.Fatal(err)
		}
		b.ReportAllocs()
		for b.Loop() {
			m.Process(in[:], out[:])
		}
	})
	b.Run("AVX2", func(b *testing.B) {
		if mac2 == nil {
			b.Skip("requires WaveNet AVX2")
		}
		plan := Parse(data)
		if plan == nil {
			b.Fatal("expected SIMD plan")
		}
		m := plan.New()
		b.ReportAllocs()
		for b.Loop() {
			m.Process(in[:], out[:])
		}
	})
}
