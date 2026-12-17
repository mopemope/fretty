package dsp

import (
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func identityRig(t *testing.T, sides ...string) Rig {
	t.Helper()
	path := filepath.Join(t.TempDir(), "identity.nam")
	data := []byte(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[1]}`)
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	var r Rig
	for i, side := range sides {
		r.Blocks = append(r.Blocks, Block{ID: fmt.Sprint(i), File: path, Kind: "nam", Branch: side, Mix: 1})
	}
	return r
}

func TestNAMProbeParallel(t *testing.T) {
	for _, extra := range []string{"left", "right"} {
		rig := identityRig(t, "", "left", "right", extra)
		render := func(padded, compensate bool, sizes ...int) ([]float32, []float32) {
			m := PrepareNAMProbe(t, rig, !padded, padded)
			if !compensate {
				m.chain.mixer = nil
			}
			m.SetMuted(false)
			l, r := make([]float32, 2048), make([]float32, 2048)
			l[0] = 1
			for i, j := 0, 0; i < len(l); j++ {
				end := min(i+sizes[j%len(sizes)], len(l))
				if ok, muted := m.ProcessStereoGeneration(l[i:end], r[i:end], l[i:end], m.Generation()); !ok || muted {
					t.Fatal("process")
				}
				i = end
			}
			if extra == "right" {
				return r, l
			}
			return l, r
		}
		peak := func(v []float32) int { return slices.Index(v, slices.Max(v)) }
		a, b := render(false, false, 512)
		if peak(a) != 144 || peak(b) != 96 {
			t.Fatal("uncompensated", peak(a), peak(b))
		}
		a, b = render(false, true, 512)
		x, y := render(false, true, 1, 17, 64, 128, 256, 512, 3)
		if peak(a) != 144 || peak(b) != 144 || !slices.Equal(x, a) || !slices.Equal(y, b) {
			t.Fatal("alignment", peak(a), peak(b))
		}
		// The old 1x Rig needs the same absolute delay on both lanes
		// before it can fade into the compensated 2x Rig.
		oldL, oldR := render(true, true, 1, 17, 64, 128, 256, 512, 3)
		if peak(oldL) != 144 || !slices.Equal(oldL, oldR) || oldL[144] != 1 {
			t.Fatal("padded 1x", peak(oldL), peak(oldR))
		}
		t.Logf("extra=%s peaks 144/96 -> %d/%d", extra, peak(a), peak(b))
	}
}

// 500 Hz has a half period of 48 frames. Uncompensated 50% Mix should
// cancel it. Moving the dry path to the filter's group delay restores it.
func TestNAMProbeDryMix(t *testing.T) {
	rig := identityRig(t, "")
	m := PrepareNAMProbe(t, rig, true, false)
	m.SetMuted(false)
	x, y := make([]float32, 4800), make([]float32, 4800)
	for i := range x {
		x[i] = float32(.5 * math.Sin(2*math.Pi*float64(i)/96))
	}
	if !m.Process(y, x) {
		t.Fatal("wet")
	}
	dry := laneState{delay: make([]float32, probeDelay)}
	var raw, corrected float64
	for i, v := range x {
		aligned := dry.push(v)
		if i < 192 {
			continue
		}
		raw = max(raw, math.Abs(float64((v+y[i])*.5)))
		corrected = max(corrected, math.Abs(float64((aligned+y[i])*.5-aligned)))
	}
	t.Logf("uncompensated peak=%g compensated max error=%g", raw, corrected)
	if !(raw < 1e-4 && corrected < 1e-4) {
		t.Fatal("parallel Mix")
	}
}
