package dsp

import (
	"math"
	"slices"
	"testing"
)

func highProbe(t *testing.T, data []byte, f int) *namProbe {
	models := make([]namProcessor, f)
	for k := range models {
		models[k] = newNAMProbe(t, data, false, nil).model
	}
	return &namProbe{model: newHighNAM(models, false)}
}

// Reference: materialize the entire high-rate signal, including inserted
// zeros, and convolve both times before discarding any samples.
func highReference(t *testing.T, data []byte, in []float32, f int) []float32 {
	h := make([]float32, 48*f+1)
	for i := range h {
		x := float64(i)/float64(f) - 24
		sinc := 1.0
		if x != 0 {
			sinc = math.Sin(math.Pi*x) / (math.Pi * x)
		}
		w := 2 * math.Pi * float64(i) / float64(len(h)-1)
		h[i] = float32(sinc * (.42 - .5*math.Cos(w) + .08*math.Cos(2*w)) / float64(f))
	}
	full := make([]float32, len(in)*f)
	for i, x := range in {
		full[i*f] = float32(f) * x
	}
	newFIR(h).scalar(full)
	phase := make([]float32, len(in))
	for k := range f {
		for i := range phase {
			phase[i] = full[i*f+k]
		}
		y := newNAMProbe(t, data, false, nil).render(phase, 512)
		for i, v := range y {
			full[i*f+k] = v
		}
	}
	newFIR(h).scalar(full)
	for i := range phase {
		phase[i] = full[i*f]
	}
	return phase
}

func TestHighNAM(t *testing.T) {
	data := probeData(t)
	x := tone(2053)
	for _, f := range []int{4, 8} {
		ref := highReference(t, data, x, f)
		got := highProbe(t, data, f).render(x, 512)
		split := highProbe(t, data, f).render(x, 1, 64, 128, 256, 512, 7, 3)
		var worst float64
		for i, v := range got {
			if !finite(v) || !finite(ref[i]) || v != split[i] {
				t.Fatalf("%dx sample %d: %g / %g / %g", f, i, v, split[i], ref[i])
			}
			worst = max(worst, math.Abs(float64(v)-float64(ref[i])))
		}
		if worst > 1e-6 || slices.Max(got) == slices.Min(got) {
			t.Fatalf("%dx error=%g or constant signal", f, worst)
		}
		t.Logf("%dx max absolute error %g", f, worst)
	}
}

func TestHighNAMGroups(t *testing.T) {
	// One frame at a time never uses a grouped dot product. Compare bits
	// across every group and ring boundary, including the trailing silence.
	data := probeData(t)
	x := append(tone(4097), make([]float32, 256)...)
	want := highProbe(t, data, 4).render(x, 1)
	p := highProbe(t, data, 4)
	sizes := []int{512, 1, 3, 4, 5, 15, 16, 17, 47, 48, 49, 128}
	var out [512]float32
	for i, block := 0, 0; i < len(x); block++ {
		n := min(sizes[block%len(sizes)], len(x)-i)
		src := x[i : i+n]
		if block%2 == 0 {
			copy(out[:], src)
			src = out[:n]
		}
		p.model.Process(src, out[:n])
		for j, v := range out[:n] {
			if !finite(v) || math.Float32bits(v) != math.Float32bits(want[i+j]) {
				t.Fatalf("frame %d: got %g, single %g", i+j, v, want[i+j])
			}
		}
		i += n
	}
	if n := testing.AllocsPerRun(100, func() { p.model.Process(x[:128], out[:128]) }); n != 0 {
		t.Fatalf("4x allocations per block: %g", n)
	}
}

func TestHighNAMDelay(t *testing.T) {
	data := []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":3,"bias":false},"weights":[0,0,1]}`)
	x := make([]float32, 512)
	x[0] = 1
	for _, f := range []int{4, 8} {
		p := highProbe(t, data, f)
		h := make([]float32, 18)
		h[17] = 1
		p.cab = newFIR(h)
		y := p.render(x, 1, 37, 128)
		var sum float64
		for _, v := range y {
			sum += float64(v)
		}
		peak := slices.Index(y, slices.Max(y))
		if peak != 67 || math.Abs(sum-1) > 1e-4 {
			t.Fatalf("%dx peak=%d sum=%g", f, peak, sum)
		}
		t.Logf("%dx peak=%d sum=%g", f, peak, sum)
	}
}

// Exercise the same preparation as the budget benchmark. A nonzero
// output and the delay alone cannot distinguish 2x from 4x or 8x.
func TestHighNAMRig(t *testing.T) {
	const file = "../nam/testdata/synthetic.nam"
	spec := Rig{Blocks: []Block{
		{ID: "a", Kind: "nam", File: file, Mix: 1},
		{ID: "b", Kind: "nam", File: file, Mix: 1},
	}}
	data := probeData(t)
	input := tone(1027)
	for i := range input {
		input[i] += float32(.2 * math.Sin(2*math.Pi*11250*float64(i)/48000))
	}
	for _, f := range []int{4, 8} {
		m := PrepareHighProbe(t, spec, f)
		want := input
		for i, stage := range m.chain.stages {
			p, ok := stage.model.(*highNAM)
			if !ok || len(p.phases) != f {
				t.Fatalf("stage %d: expected %d phases", i, f)
			}
			want = highReference(t, data, want, f)
		}
		m.SetMuted(false)
		got := make([]float32, len(input))
		if ok, muted := m.ProcessBlock(got, input); !ok || muted {
			t.Fatalf("%dx route failed", f)
		}
		var worst, squares float64
		for i, v := range got {
			d := float64(v) - float64(want[i])
			worst = max(worst, math.Abs(d))
			squares += d * d
		}
		if !(worst <= 1e-6) || slices.Max(got) == slices.Min(got) {
			t.Fatalf("%dx error=%g or constant signal", f, worst)
		}
		t.Logf("%dx two stages: max absolute error %g RMSE %g", f, worst, math.Sqrt(squares/float64(len(got))))
	}
}
