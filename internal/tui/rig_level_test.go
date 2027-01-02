package tui

import (
	"context"
	"math"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

func matchedPanel(t *testing.T, s *library.Session, q config.Preset) (panel, *dsp.Mono) {
	t.Helper()
	s.MatchLevel = func(ctx context.Context, base config.Preset, m *dsp.Mono) error {
		return toneplan.MatchRigLevel(ctx, base, m, config.Audio{MatchRigLevels: true})
	}
	ready, err := library.PrepareAtTempo(q, 120)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.MatchLevel(t.Context(), ready.Preset, ready.Mono); err != nil {
		t.Fatal(err)
	}
	return sessionPanel(ready, s), ready.Mono
}

// Memory-only DSP. Run with the global Rig active.
func measureMatchedOutput(t *testing.T, m *dsp.Mono) (float64, float64) {
	t.Helper()
	db, ok := m.RigTrimDB()
	if !ok || m.Bypassed() {
		t.Fatal("expected active matched Rig")
	}
	var x, y [512]float32
	for i := range x {
		x[i] = .05
	}
	m.SetMuted(false)
	defer m.SetMuted(true)
	if !m.Process(y[:], x[:]) || !(y[511] > 0) {
		t.Fatal("render failed")
	}
	return db, float64(y[511])
}

func TestSongSceneRigLevel(t *testing.T) {
	for _, mode := range []string{"wet", "stage_bypass"} {
		t.Run(mode, func(t *testing.T) {
			p, s := customShowPanel(t, func(q *config.Preset) { q.Rig.Blocks[0].Bypass = mode == "stage_bypass" })
			q := p.currentPreset()
			p, active := matchedPanel(t, s, q)
			savedTrim, _ := active.RigTrimDB()
			ref := p.rigRef()
			bank := library.SceneBank{Rig: ref, Count: 1, Chain: library.SceneChain(q.Rig)}
			bank.Slots[0] = &library.Scene{Name: "scene", Input: 12, Output: 0, Edit: p.controls.Settings()}
			s.Show.Banks = []library.SceneBank{bank}
			s.Show.Songs = []library.Song{{Name: "song", Rig: ref, Scene: 1, BPM: 120}}
			same, cmd := p.recallSong(0)
			if cmd != nil {
				t.Fatal("same rig started worker")
			}
			p = same.(panel)
			if p.input != 12 {
				t.Fatal("not recalled", p.saveNotice)
			}
			other, _ := testLibrary(t)
			other.attachLibrary(s, other.rigSource)
			_, cmd = other.recallSong(0)
			if cmd == nil {
				t.Fatal("no worker", other.saveNotice)
			}
			result := cmd().(libraryResult)
			if result.err != nil {
				t.Fatal(result.err)
			}
			if p.controls.Settings() != result.next.Mono.Settings() {
				t.Fatal("inconsistent settings")
			}
			for _, m := range []*dsp.Mono{active, result.next.Mono} {
				if in, out := m.GainTargets(); in != 12 || out != 0 {
					t.Fatal("unexpected gains", in, out)
				}
			}
			db1, y1 := measureMatchedOutput(t, active)
			db2, y2 := measureMatchedOutput(t, result.next.Mono)
			delta := 20 * math.Log10(y1/y2)
			t.Logf("same Rig trim=%+.6f output=%.6f, reload trim=%+.6f output=%.6f, delta=%+.6f dB", db1, y1, db2, y2, delta)
			if db1 != savedTrim || math.Abs(db1-db2) > .001 || math.Abs(delta) > .001 {
				t.Error("same song different gains")
			}
		})
	}
}

func TestPreviewRestoresRigLevel(t *testing.T) {
	for _, mode := range []string{"wet", "stage_bypass"} {
		t.Run(mode, func(t *testing.T) {
			p, s := testLibrary(t)
			q := p.currentPreset()
			q.Rig.Blocks[0].Bypass = mode == "stage_bypass"
			p, active := matchedPanel(t, s, q)
			p.input = -6
			if !p.publishGains() {
				t.Fatal("input change failed")
			}
			before, y1 := measureMatchedOutput(t, active)
			// The preview gets its own match. Reverting must never remeasure
			// the edited one-stage Rig or depend on calibration I/O.
			match := s.MatchLevel
			s.MatchLevel = func(ctx context.Context, base config.Preset, m *dsp.Mono) error {
				if len(base.Rig.Blocks) != 2 {
					t.Fatal("remeasured backup")
				}
				return match(ctx, base, m)
			}
			sendLibrary(&p, 'i')
			sendLibrary(&p, 'd')
			cmd := sendLibrary(&p, 'v')
			if cmd == nil {
				t.Fatal("no preview")
			}
			_, quit := p.Update(cmd())
			if quit == nil || s.Return == nil {
				t.Fatal("no backup")
			}
			if _, ok := s.Next.Mono.RigTrimDB(); !ok {
				t.Fatal("unmatched preview")
			}
			p = sessionPanel(s.Next, s)
			if sendLibrary(&p, 'n') == nil || s.Return != nil {
				t.Fatal("no return")
			}
			p = sessionPanel(s.Next, s)
			if p.input != -6 || p.controls.Settings() != active.Settings() || !p.ampUnsaved() {
				t.Fatal("state mismatch")
			}
			in1, out1 := active.GainTargets()
			in2, out2 := s.Next.Mono.GainTargets()
			if in1 != -6 || in2 != in1 || out1 != out2 {
				t.Fatal("unexpected gains", in1, out1, in2, out2)
			}
			after, y2 := measureMatchedOutput(t, s.Next.Mono)
			delta := 20 * math.Log10(y2/y1)
			t.Logf("before trim=%+.6f output=%.6f, reverted trim=%+.6f output=%.6f, delta=%+.6f dB", before, y1, after, y2, delta)
			if math.Abs(before-after) > .001 || math.Abs(delta) > .001 {
				t.Error("preview changed Rig trim")
			}
		})
	}
}

func TestPreviewLiveReturnZeroTrim(t *testing.T) {
	p, s := livePanel(t, true)
	q := p.currentPreset()
	ready, err := library.Prepare(q)
	if err != nil {
		t.Fatal(err)
	}
	ready.Mono.SetRigTrimDB(0)
	p = sessionPanel(ready, s)
	s.MatchLevel = func(_ context.Context, _ config.Preset, m *dsp.Mono) error {
		m.SetRigTrimDB(-3)
		return nil
	}
	showKeys(&p, 'u', 'g', 'd')
	for _, key := range []rune{'v', 'n'} {
		cmd := sendLibrary(&p, key)
		if cmd == nil {
			t.Fatalf("missing %c worker", key)
		}
		msg := cmd().(libraryResult)
		if msg.err != nil || msg.fade == nil {
			t.Fatalf("missing %c fade: %v", key, msg.err)
		}
		want := -3.
		if key == 'n' {
			want = 0
		}
		if db, ok := msg.next.Mono.RigTrimDB(); !ok || db != want {
			t.Fatalf("%c fade candidate trim %g, enabled %t", key, db, ok)
		}
		applyPackMessage(&p, msg)
		applyPackMessage(&p, meterTick{})
	}
}
