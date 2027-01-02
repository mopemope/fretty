package dsp

import (
	"fmt"
	"math"
	"slices"
	"testing"
)

// Isolate a net 0 dB switch using the repository's linear identity NAM.
func TestOversampledGainSwitch(t *testing.T) {
	for _, factor := range []int{1, 2, 4} {
		for _, mode := range []string{"wet", "stage_bypass", "global_bypass"} {
			for _, stages := range []int{1, 2} {
				t.Run(fmt.Sprintf("%dx/%s/%d", factor, mode, stages), func(t *testing.T) {
					r := identityRig(t, make([]string, stages)...)
					for i := range r.Blocks {
						r.Blocks[i].Bypass = mode == "stage_bypass"
					}
					m, err := new(RigBuilder).PrepareFactor(r, factor)
					if err != nil {
						t.Fatal(err)
					}
					if m.OversampleFactor() != factor {
						t.Fatal("unexpected oversampling factor")
					}
					m.SetGains(12, -12)
					m.SetBypass(mode == "global_bypass")
					m.SetMuted(false)
					var x, y, z [512]float32
					for i := range x {
						x[i] = .7
					}
					render := func() {
						t.Helper()
						for i := 0; i < 512; i += 128 {
							if ok, muted := m.ProcessStereoGeneration(y[i:i+128], z[i:i+128], x[i:i+128], m.Generation()); !ok || muted {
								t.Fatal("render failed or muted")
							}
						}
						if y != z {
							t.Fatal("different left and right outputs")
						}
					}
					render()
					before := y[511]
					if err := m.SetGainTarget(-12, 12); err != nil {
						t.Fatal(err)
					}
					render()
					peak := slices.Max(y[:])
					t.Logf("latency=%d before=%.6f peak=%.6f final=%.6f overshoot=%.3f dB", m.OversampleDelay(), before, peak, y[511], 20*math.Log10(float64(peak/before)))
					if math.Abs(float64(before)-.7) > .001 || math.Abs(float64(y[511])-.7) > .001 {
						t.Fatal("unexpected endpoint")
					}
					if peak-before > .001 || before-slices.Min(y[:]) > .001 {
						t.Error("gain switch changed level")
					}
				})
			}
		}
	}
}

// Compensate the same INPUT change on each branch and after the merge.
// The identity filters have slight ripple, so allow 0.001 absolute error
// around the nominal 0.7, including at rapid reversals.
func TestOversampledStageGainRetarget(t *testing.T) {
	for _, mode := range []string{"branch", "post", "amp"} {
		t.Run(mode, func(t *testing.T) {
			r := identityRig(t, "left", "right", "right", "post")
			r.Drive2x = true
			m, err := new(RigBuilder).PrepareFactor(r, 2)
			if err != nil {
				t.Fatal(err)
			}
			if m.OversampleDelay() != 4*namDelay {
				t.Fatal(m.OversampleDelay())
			}
			set := func(in int) {
				t.Helper()
				e := m.Settings()
				switch mode {
				case "branch":
					e.Blocks[0].OutDB = -in
					e.Blocks[2].InDB = -in
				case "post":
					e.Blocks[3].InDB = -in
				case "amp":
					e.Blocks[3].AmpGain = AmpGain{DB: -in, Compensate: true}
					e.Blocks[3].OutDB = -in / 2
				}
				if err := m.UpdateEffectsAndGains(e, in, 0); err != nil {
					t.Fatal(err)
				}
			}
			var x, l, right [512]float32
			for i := range x {
				x[i] = .7
			}
			render := func(n int) {
				t.Helper()
				if ok, muted := m.ProcessStereoGeneration(l[:n], right[:n], x[:n], m.Generation()); !ok || muted {
					t.Fatal("render")
				}
			}
			set(12)
			m.SetMuted(false)
			render(512)
			for i, n := range []int{17, 127, 512, 512} {
				set([]int{-12, 6, -12, 12}[i])
				render(n)
				for j := range n {
					if math.Abs(float64(l[j])-.7) > .001 || math.Abs(float64(right[j])-.7) > .001 {
						t.Fatalf("step %d, frame %d: %g %g", i, j, l[j], right[j])
					}
				}
			}
		})
	}
}

func TestOversampledGainMute(t *testing.T) {
	r := identityRig(t, "", "")
	m, err := new(RigBuilder).PrepareFactor(r, 4)
	if err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	var x, y [512]float32
	for i := range x {
		x[i] = .7
	}
	if !m.Process(y[:], x[:]) {
		t.Fatal("prime")
	}
	in := 12
	if allocs := testing.AllocsPerRun(100, func() {
		in = -in
		if m.SetGainTarget(in, -in) != nil || !m.Process(y[:17], x[:17]) {
			t.Fatal("gain switch")
		}
	}); allocs != 0 {
		t.Fatal("allocations during retarget", allocs)
	}
	// No callback while muted. The very first samples after unmute must
	// already use the new pair, even with old ramps in flight.
	m.SetMuted(true)
	m.SetGains(0, 0)
	m.SetMuted(false)
	m.SetBypass(true)
	if !m.Process(y[:], x[:]) {
		t.Fatal("resume")
	}
	for i, v := range y {
		want := float32(0)
		if i >= m.OversampleDelay() {
			want = .7
		}
		if v != want {
			t.Fatalf("frame %d: %g, want %g", i, v, want)
		}
	}
}
