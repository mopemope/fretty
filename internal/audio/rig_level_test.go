package audio

import (
	"math"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

func TestRigLevelMatch(t *testing.T) {
	// Only the last stereo IR differs. A shared gain must cancel the
	// 4:1 difference to float32 precision without moving the stereo image.
	load := func(gain float32, enabled bool) *dsp.Mono {
		rig := testIRRig(t, 1, []float32{gain, gain * 2})
		ready, err := library.Prepare(config.Preset{Rig: &rig, OutputDB: -6})
		if err != nil {
			t.Fatal(err)
		}
		m := ready.Mono
		if err := toneplan.MatchRigLevel(t.Context(), ready.Preset, m, config.Audio{MatchRigLevels: enabled}); err != nil {
			t.Fatal(err)
		}
		if !m.Muted() || m.Settings().Blocks[1].OutDB != 0 {
			t.Fatal("changed controls")
		}
		if _, out := m.GainTargets(); out != -6 {
			t.Fatal(out)
		}
		m.SetMuted(false)
		return m
	}
	render := func(m *dsp.Mono, n int) []float32 {
		l, r := make([]float32, 2048), make([]float32, 2048)
		for i := range l {
			l[i] = .18 * float32(math.Sin(.031*float64(i)))
		}
		for i := 0; i < len(l); i += n {
			end := min(i+n, len(l))
			if ok, muted := m.ProcessStereoGeneration(l[i:end], r[i:end], l[i:end], 0); !ok || muted {
				t.Fatal("render failed")
			}
		}
		for i := range l {
			if r[i] != l[i]*2 {
				t.Fatal("stereo balance", i)
			}
		}
		return l
	}
	a, b := load(4, true), load(16, true)
	x, y := render(a, 128), render(b, 37)
	var peak, delta float64
	for i, v := range x {
		peak = max(peak, math.Abs(float64(v)))
		delta = max(delta, math.Abs(float64(v-y[i])))
	}
	if peak == 0 || delta > peak*1e-6 {
		t.Fatalf("peak %g, max error %g", peak, delta)
	}
	t.Logf("12.04 dB apart, matched peak %g, max error %g", peak, delta)
	if db, ok := load(16, false).RigTrimDB(); ok || db != 0 {
		t.Fatal("disabled", db)
	}
	if db, ok := load(.001, true).RigTrimDB(); !ok || db != 0 {
		t.Fatal("quiet Rig boosted", db)
	}
}
