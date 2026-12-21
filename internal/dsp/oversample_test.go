package dsp

import (
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestOversampleMix(t *testing.T) {
	for _, factor := range []int{2, 4} {
		t.Run(fmt.Sprintf("%dx", factor), func(t *testing.T) {
			for _, mode := range []string{"mix", "stage bypass", "global bypass", "tuner"} {
				t.Run(mode, func(t *testing.T) {
					rig := identityRig(t, "")
					rig.Blocks[0].Mix = .5
					rig.Blocks[0].Bypass = mode == "stage bypass"
					m, err := new(RigBuilder).PrepareFactor(rig, factor)
					if err != nil {
						t.Fatal(err)
					}
					if m.OversampleDelay() != 48 || m.WarmupSamples() != 96 {
						t.Fatal("latency")
					}
					m.SetMuted(false)
					x, y := make([]float32, 2048), make([]float32, 2048)
					for i := range x {
						x[i] = float32(.5 * math.Sin(2*math.Pi*float64(i)/96))
					}
					if !m.Process(y[:512], x[:512]) {
						t.Fatal("prime")
					}
					m.SetBypass(mode == "global bypass")
					generation := m.Generation()
					if mode == "tuner" {
						generation |= 1
					}
					if ok, muted := m.ProcessGeneration(y[512:], x[512:], generation); !ok || muted {
						t.Fatal("process")
					}
					for i := 192; i < len(x); i++ {
						if math.Abs(float64(y[i]-x[i-48])) > 1e-4 {
							t.Fatalf("sample %d: %g want %g", i, y[i], x[i-48])
						}
					}
				})
			}
		})
	}
}

func TestOversampleMerge(t *testing.T) {
	for _, factor := range []int{2, 4} {
		t.Run(fmt.Sprintf("%dx", factor), func(t *testing.T) {
			rig := identityRig(t, "left", "right", "right", "post")
			rig.Mixer = &Mixer{Left: Lane{Pan: -100}, Right: Lane{Pan: 100, Invert: true}, AutoAlign: true}
			for _, bypass := range []bool{false, true} {
				rig.Blocks[3].Mix = .5
				rig.Blocks[3].Bypass = bypass
				m, err := new(RigBuilder).PrepareFactor(rig, factor)
				if err != nil {
					t.Fatal(err)
				}
				if m.OversampleDelay() != 144 || m.chain.mixer.lag != 0 {
					t.Fatal("alignment")
				}
				m.SetMuted(false)
				l, r := make([]float32, 512), make([]float32, 512)
				l[0] = 1
				if ok, muted := m.ProcessStereoGeneration(l, r, l, m.Generation()); !ok || muted {
					t.Fatal("process")
				}
				if slices.Index(l, slices.Max(l)) != 144 || slices.Index(r, slices.Min(r)) != 144 {
					t.Fatal("merged dry timing")
				}
				var sumL, sumR float32
				for i := range l {
					sumL += l[i]
					sumR += r[i]
				}
				want := float32(.5)
				if bypass {
					want = 1
				}
				if math.Abs(float64(sumL-want))+math.Abs(float64(sumR+want)) > 1e-4 {
					t.Fatal(sumL, sumR)
				}
			}
			rig.Mixer.Left.DelaySamples = 7
			m, err := new(RigBuilder).PrepareFactor(rig, factor)
			if err != nil || len(m.chain.mixer.left.delay) != 55 || rig.Mixer.Left.DelaySamples != 7 {
				t.Fatal("manual delay", err)
			}
		})
	}
}

func TestOversampleMute(t *testing.T) {
	for _, factor := range []int{2, 4} {
		t.Run(fmt.Sprintf("%dx", factor), func(t *testing.T) {
			rig := identityRig(t, "")
			rig.Blocks[0].Mix = .5
			m, err := new(RigBuilder).PrepareFactor(rig, factor)
			if err != nil {
				t.Fatal(err)
			}
			m.SetMuted(false)
			if !m.Process(make([]float32, 1), []float32{1}) {
				t.Fatal("prime")
			}
			m.SetMuted(true)
			if !m.Process(make([]float32, 1), nil) {
				t.Fatal("mute")
			}
			m.SetMuted(false)
			m.SetBypass(true)
			out := make([]float32, 128)
			if !m.Process(out, nil) || slices.ContainsFunc(out, func(v float32) bool { return v != 0 }) {
				t.Fatal("stale delay")
			}
		})
	}
}

// Enter bypass with an impulse still in the interpolator (1 frame)
// or already in the decimator (32 frames). Neither tail may resume.
func TestOversampleStageBypassDropsWetTail(t *testing.T) {
	for _, factor := range []int{2, 4} {
		t.Run(fmt.Sprintf("%dx", factor), func(t *testing.T) {
			for _, frames := range []int{1, 32} {
				m, err := new(RigBuilder).PrepareFactor(identityRig(t, ""), factor)
				if err != nil {
					t.Fatal(err)
				}
				m.SetMuted(false)
				if !m.Process(make([]float32, frames), []float32{1}) {
					t.Fatal("prime")
				}
				e := m.Settings()
				e.Blocks[0].Bypass = true
				if err := m.UpdateEffects(e); err != nil {
					t.Fatal(err)
				}
				if !m.Process(make([]float32, 1), nil) {
					t.Fatal("bypass")
				}
				e.Blocks[0].Bypass = false
				if err := m.UpdateEffects(e); err != nil {
					t.Fatal(err)
				}
				out := make([]float32, 128)
				if !m.Process(out, nil) || slices.ContainsFunc(out, func(x float32) bool { return x != 0 }) {
					t.Errorf("after %d input samples: stale wet peak %g", frames, slices.Max(out))
				}
			}
		})
	}
}

// Keep the original 96 kHz direct convolution as an independent check of
// phase order, rounding and history across arbitrary callback boundaries.
func TestOversampleDirectFIR(t *testing.T) {
	data := probeData(t)
	model := func() namProcessor {
		m, err := NewNAM(data)
		if err != nil {
			t.Fatal(err)
		}
		return m.model
	}
	// Use the pre-optimization coefficients independently of halfBand so
	// changing the production window cannot also change the reference.
	taps := make([]float32, 97)
	taps[48] = .5
	for i := 1; i < len(taps); i += 2 {
		a := math.Pi * float64(i-48)
		taps[i] = float32(math.Sin(a/2) / a * (.42 + .5*math.Cos(a/48) + .08*math.Cos(a/24)))
	}
	up, down := newFIR(taps), newFIR(taps)
	even, odd := model(), model()
	dut := newDoubleNAM(model(), model(), false)
	input := make([]float32, 9233)
	rng := rand.New(rand.NewPCG(31, 97))
	for i := range input[:len(input)-256] {
		input[i] = rng.Float32()*2 - 1
	}
	sizes := []int{128, 1, 15, 16, 17, 47, 48, 49, 64, 256, 512, 3}
	for start, j := 0, 0; start < len(input); j++ {
		n := min(sizes[j%len(sizes)], len(input)-start)
		src := input[start : start+n]
		hi := make([]float32, 2*n)
		a, b := make([]float32, n), make([]float32, n)
		for i, v := range src {
			hi[2*i] = 2 * v
		}
		// Keep the reference independent of the shared SIMD FIR.
		up.scalar(hi)
		for i := range a {
			a[i], b[i] = hi[2*i], hi[2*i+1]
		}
		even.Process(a, a)
		odd.Process(b, b)
		for i := range a {
			hi[2*i], hi[2*i+1] = a[i], b[i]
		}
		down.scalar(hi)
		got := make([]float32, n)
		if j%2 == 0 {
			copy(got, src)
			dut.Process(got, got)
		} else {
			dut.Process(src, got)
		}
		for i, v := range got {
			if !finite(v) || math.Float32bits(v) != math.Float32bits(hi[2*i]) {
				t.Fatalf("frame %d: got %g, direct %g", start+i, v, hi[2*i])
			}
		}
		start += n
	}
}

func TestOversampleOverflow(t *testing.T) {
	for _, factor := range []int{2, 4} {
		t.Run(fmt.Sprintf("%dx", factor), func(t *testing.T) {
			// The last sample stays finite through both gains. Only the right
			// interpolator overflows, after the left has rendered the impulse.
			rig := identityRig(t, "left", "right")
			rig.Blocks[1].InDB = 6
			m, err := new(RigBuilder).PrepareFactor(rig, factor)
			if err != nil {
				t.Fatal(err)
			}
			m.SetMuted(false)
			l, r := make([]float32, 128), make([]float32, 128)
			for i := range 2 {
				l[0] = 1
				if i == 0 {
					l[127] = math.MaxFloat32 / float32(factor+1)
				}
				if ok, _ := m.ProcessStereoGeneration(l, r, l, m.Generation()); ok {
					t.Fatal("overflow not latched")
				}
				for i := range l {
					if l[i] != 0 || r[i] != 0 {
						t.Fatal("audible fault")
					}
				}
			}
		})
	}
}
