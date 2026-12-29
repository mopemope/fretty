package audio

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestOversampleAdmission(t *testing.T) {
	a := config.Audio{SampleRateHz: 48000, BlockFrames: 128}
	spec := testRig(t, 1, 1)
	p := config.Preset{Rig: &spec}
	normal, err := library.Prepare(p)
	if err != nil || normal.Mono.OversampleDelay() != 0 {
		t.Fatal("default", err)
	}
	for _, tc := range []struct {
		name   string
		frames int
		result admission
		want   int
	}{
		{"allowed", 128, admitted, 48}, {"over", 128, overBudget, 0}, {"unknown", 96, unassessed, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			audio := a
			audio.BlockFrames = tc.frames
			var measured *dsp.Mono
			ready, result, err := prepareOversample(t.Context(), p, audio, "2", 40, func(_ context.Context, m *dsp.Mono, got config.Audio) (admission, error) {
				if got != audio || m.OversampleDelay() != 48 || m.DelayTempo() != 40 {
					t.Fatal("wrong candidate")
				}
				measured = m
				return tc.result, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if ready.Mono.DelayTempo() != 40 || result != tc.result || (measured == nil) != (tc.frames == 96) || ready.Mono == measured || !ready.Mono.Muted() || ready.Mono.OversampleDelay() != tc.want || ready.Preset.Rig.Blocks[0].SHA256 == "" {
				t.Fatal("admission")
			}
		})
	}
	if spec.Blocks[0].SHA256 != "" {
		t.Fatal("modified source")
	}
	errDSP := errors.New("fault")
	if _, _, err := prepareOversample(t.Context(), p, a, "2", 40, func(context.Context, *dsp.Mono, config.Audio) (admission, error) { return unassessed, errDSP }); !errors.Is(err, errDSP) {
		t.Fatal("fault masked", err)
	}
	single := config.Preset{ModelFile: postNAM(t).File}
	if _, _, err := prepareOversample(t.Context(), single, a, "2", 40, func(context.Context, *dsp.Mono, config.Audio) (admission, error) {
		if err := os.WriteFile(single.ModelFile, []byte(doubleGainModel+" "), 0600); err != nil {
			t.Fatal(err)
		}
		return admitted, nil
	}); err == nil {
		t.Fatal("changed model accepted")
	}
}

// The budget probe must accept every input channel the device layout can
// carry, not only the first two of a stereo capture.
func TestOversampleInputChannel(t *testing.T) {
	for _, ch := range []int{0, 1, 2, 3, 31} {
		// A loaded host may miss the budget. Only an unassessed result is wrong.
		if result, err := checkSingle(t.Context(), &dsp.Mono{}, config.Audio{SampleRateHz: 48000, BlockFrames: 128, InputChannel: ch}); err != nil || result == unassessed {
			t.Fatal(ch, result, err)
		}
	}
	if result, err := checkSingle(t.Context(), &dsp.Mono{}, config.Audio{SampleRateHz: 48000, BlockFrames: 128, InputChannel: 32}); err != nil || result != unassessed {
		t.Fatal("channel beyond the capture limit", result, err)
	}
}

func TestOversampleTransition(t *testing.T) {
	spec := testRig(t, 1, 1)
	p, err := library.Pin(config.Preset{Rig: &spec})
	if err != nil {
		t.Fatal(err)
	}
	old, err := spec.Prepare2x()
	if err != nil {
		t.Fatal(err)
	}
	r, err := newRoute(2, 0, 128, old)
	if err != nil {
		t.Fatal(err)
	}
	old.SetMuted(false)
	next, err := library.Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	trace := &switchTrace{}
	ctx := context.WithValue(t.Context(), switchKey{}, trace)
	if fade, err := r.evaluate(ctx, p, next); err != nil || fade != nil || !next.Mono.Muted() || trace.preflight.Load() != "delay_mismatch" {
		t.Fatal("2x to 1x must restart", err)
	}
	next.Mono, err = new(dsp.RigBuilder).PrepareFactor(spec, 4)
	if err != nil {
		t.Fatal(err)
	}
	if fade, err := r.evaluate(ctx, p, next); err != nil || fade != nil || !next.Mono.Muted() || trace.preflight.Load() != "factor_mismatch" {
		t.Fatal("same delay with different factors must restart", err)
	}
	extra := spec.Blocks[0]
	extra.ID = "extra"
	spec.Blocks = append(spec.Blocks, extra)
	next.Mono, err = spec.Prepare2x()
	if err != nil {
		t.Fatal(err)
	}
	if fade, err := r.evaluate(t.Context(), p, next); err != nil || fade != nil {
		t.Fatal("different 2x latencies", err)
	}
	next.Mono, err = p.Rig.Prepare2x()
	if err != nil {
		t.Fatal(err)
	}
	poll := r.startFade(t.Context(), old, next.Mono)
	tr := r.pending.Load()
	if poll == nil || tr.pos != -96 {
		t.Fatal("missing FIR history")
	}
	tr.deadline = time.Hour
	in, out := make([]byte, 128*8), make([]byte, 128*8)
	if n := testing.AllocsPerRun(32, func() { tr.pos = 0; r.data(out, in, 128) }); n != 0 || r.halted() {
		t.Fatal("callback", n)
	}
	tr.pos = -96
	for range 9 {
		r.data(out, in, 128)
	}
	if done, ok := poll(); !done || !ok || r.active.Load() != next.Mono {
		t.Fatal("fade failed")
	}
}

func TestAutoQuality(t *testing.T) {
	spec := testRig(t, 1, 1)
	for _, tc := range []struct {
		mode                string
		limit, want, checks int
	}{
		{"auto", 4, 4, 1}, {"auto", 2, 2, 2}, {"auto", 1, 1, 2}, {"4", 2, 1, 1},
	} {
		calls := 0
		ready, _, err := prepareOversample(t.Context(), config.Preset{Rig: &spec}, config.Audio{SampleRateHz: 48000, BlockFrames: 256}, tc.mode, 40, func(_ context.Context, m *dsp.Mono, _ config.Audio) (admission, error) {
			calls++
			if m.OversampleFactor() != 4/calls {
				t.Fatal("wrong order")
			}
			if m.OversampleFactor() > tc.limit {
				return overBudget, nil
			}
			return admitted, nil
		})
		if err != nil || calls != tc.checks || ready.Mono.OversampleFactor() != tc.want || !ready.Mono.Muted() || ready.Mono.NAMBackend() != "Go" {
			t.Fatal(tc, calls, err)
		}
	}
}

func TestAutoStopsOnError(t *testing.T) {
	spec := testRig(t, 1, 1)
	fault := errors.New("inference failed")
	for _, cancelled := range []bool{false, true} {
		ctx, cancel := context.WithCancel(t.Context())
		calls := 0
		ready, _, err := prepareOversample(ctx, config.Preset{Rig: &spec}, config.Audio{SampleRateHz: 48000, BlockFrames: 256}, "auto", 40, func(context.Context, *dsp.Mono, config.Audio) (admission, error) {
			calls++
			if cancelled {
				cancel()
				return overBudget, nil
			}
			return overBudget, fault
		})
		cancel()
		want := fault
		if cancelled {
			want = context.Canceled
		}
		if !errors.Is(err, want) || calls != 1 || ready != nil {
			t.Fatal("unexpected retry or masked failure", calls, err)
		}
	}
}
