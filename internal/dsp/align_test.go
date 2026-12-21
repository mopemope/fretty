package dsp

import (
	"encoding/binary"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func TestSpread(t *testing.T) {
	for _, tc := range []struct {
		spread int
		l, r   float32
	}{{-100, .5, .5}, {-50, .75, .25}, {0, 1, 0}, {100, 1.5, -.5}} {
		m := mixerRig(t, Mixer{Spread: tc.spread, Left: Lane{Pan: -100, Solo: true}}, false)
		l, r := []float32{1}, []float32{0}
		if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); !ok || l[0] != tc.l || r[0] != tc.r {
			t.Fatal(tc, l, r)
		}
		if !m.Process(l, []float32{1}) || l[0] != .5 {
			t.Fatal("mono sum", l)
		}
	}
	for _, s := range []int{-101, 101} {
		if (Mixer{Spread: s}).validate() == nil {
			t.Fatal(s)
		}
	}
}

func TestAlign(t *testing.T) {
	makeIR := func(id string, gain float32, offsets ...int) Block {
		data := monoWave(4, offsets[len(offsets)-1]+1)
		for _, i := range offsets {
			binary.LittleEndian.PutUint32(data[44+4*i:], math.Float32bits(gain))
		}
		file := filepath.Join(t.TempDir(), id+".wav")
		if err := os.WriteFile(file, data, 0600); err != nil {
			t.Fatal(err)
		}
		return Block{ID: id, Branch: id, Kind: "ir", File: file, Mix: 1}
	}
	a, b := makeIR("left", 1, 13), makeIR("right", -.5, 526)
	mix := Mixer{AutoAlign: true, Left: Lane{Pan: -100}, Right: Lane{Pan: 100, Invert: true}}
	rig := Rig{Mixer: &mix, Blocks: []Block{a, b}}
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if l, r := m.Alignment(); l != 513 || r != 0 || mix.Left.DelaySamples != 0 {
		t.Fatal(l, r, mix)
	}
	m.SetMuted(false)
	l, r := make([]float32, 1025), make([]float32, 1025)
	l[0] = 1
	if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); !ok {
		t.Fatal("fault")
	}
	for i, v := range l {
		var want float32
		if i == 526 {
			want = 1
		}
		if v != want || r[i] != want*.5 {
			t.Fatal(i, v, r[i])
		}
	}
	if a := testing.AllocsPerRun(100, func() {
		if ok, muted := m.ProcessStereoGeneration(l[:128], r[:128], nil, 0); !ok || muted {
			t.Fatal("fault")
		}
	}); a != 0 {
		t.Fatal(a)
	}
	rig.Blocks[1] = makeIR("right", 1, 1)
	m, err = rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if l, r := m.Alignment(); l != 0 || r != 12 {
		t.Fatal(l, r)
	}
	for _, ir := range []Block{makeIR("right", 0, 5), makeIR("right", 1, 1, 30), makeIR("right", 1e-9, 3)} {
		rig.Blocks[1] = ir
		m, err = rig.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		if l, r := m.Alignment(); l != 0 || r != 0 {
			t.Fatal(l, r)
		}
	}
	rig.Blocks[1] = b
	mix.Right.DelaySamples = 7
	m, err = rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if l, r := m.Alignment(); l != 0 || r != 0 || len(m.chain.mixer.right.delay) != 7 {
		t.Fatal(l, r)
	}
}

// The runner-up must be a separate correlation peak. The main lobe of
// band-limited output, such as a dark cabinet, is wide but not ambiguous.
func TestAlignBandLimited(t *testing.T) {
	burst := func(period int) []float32 {
		x := make([]float32, 6144)
		state := uint32(7)
		for i := range 1024 {
			if period > 0 && i >= period {
				x[i] = x[i-period]
				continue
			}
			state = state*1664525 + 1013904223
			x[i] = (float32(state>>8)/(1<<24) - .5) * .25
		}
		return x
	}
	delayed := func(x []float32, n int) []float32 {
		y := make([]float32, len(x))
		copy(y[n:], x)
		return y
	}
	for _, a := range []float32{.9, .97} {
		left := burst(0)
		var y float32
		for i, v := range left {
			y = (1-a)*v + a*y
			left[i] = y
		}
		right := delayed(left, 100)
		if lag := estimateLag(left, right); lag != 100 {
			t.Fatal("one-pole", a, lag)
		}
		if lag := estimateLag(right, left); lag != -100 {
			t.Fatal("one-pole reversed", a, lag)
		}
	}
	// A periodic burst correlates almost as well one period away.
	left := burst(64)
	if lag := estimateLag(left, delayed(left, 100)); lag != 0 {
		t.Fatal("periodic", lag)
	}
}

func TestAlignPeakThresholds(t *testing.T) {
	check := func(l, r []float32, want int) {
		t.Helper()
		if got := estimateLag(l, r); got != want {
			t.Fatalf("lag = %d, want %d", got, want)
		}
		if got := estimateLag(r, l); got != -want {
			t.Fatalf("reversed lag = %d, want %d", got, -want)
		}
	}
	// A single impulse against two peaks with unit combined energy.
	// The stronger one has inverted polarity at the last permitted lag.
	for _, tc := range []struct {
		peak float64
		want int
	}{{.849999, 0}, {.850001, MaxLaneDelay}} {
		l, r := make([]float32, 6144), make([]float32, 6144)
		l[5] = 1
		r[5+MaxLaneDelay] = -float32(tc.peak)
		r[5] = float32(math.Sqrt(1 - tc.peak*tc.peak))
		check(l, r, tc.want)
	}
	// Ten equal pulses give a separate peak of 9/10 one period away.
	// Perturb the last pulse to straddle the required gap of 0.1.
	for _, tc := range []struct {
		last float32
		want int
	}{{.999999, 0}, {1.000001, 491}} {
		l, r := make([]float32, 6144), make([]float32, 6144)
		for i := range 10 {
			l[i*37] = 1
		}
		l[9*37] = tc.last
		copy(r[491:], l)
		check(l, r, tc.want)
	}
}
