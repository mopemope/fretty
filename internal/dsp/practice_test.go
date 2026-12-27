package dsp

import (
	"slices"
	"testing"
)

func TestPracticeDelayRepeat(t *testing.T) {
	for _, pre := range []bool{false, true} {
		for _, tc := range []struct {
			sync         string
			bpm100, echo int
		}{
			{"1/4", 9000, 32000}, {"1/4", 9600, 30000}, {"1/4", 9075, 31736},
			{"1/8", 2000, 72000}, {"1/4", 2000, 24000}, {"1/4", 30000, 9600}, {"", 9000, 480},
		} {
			m := fxProcessor(t, FX{Delay: Delay{Enabled: true, Sync: tc.sync, TimeMS: 10, Pre: pre, Mix: 1}})
			m.SetDelayTempo(120)
			left, right := make([]float32, tc.echo+1), make([]float32, tc.echo+1)
			left[0] = 1
			for i := 0; i < len(left); i += 127 {
				j := min(i+127, len(left))
				ok, muted, _ := m.BeginPlayback().ProcessPracticeGuitar(left[i:j], right[i:j], 0, PracticeTempo{BPM100: tc.bpm100})
				if !ok || muted {
					t.Fatal(tc)
				}
			}
			if !slices.Equal(left, right) || left[tc.echo] != 1 || m.DelayTempo() != 120 {
				t.Fatalf("pre=%v %+v echo=%g", pre, tc, left[tc.echo])
			}
			for _, x := range left[:tc.echo] {
				if x != 0 {
					t.Fatal("early echo", tc)
				}
			}
		}
	}
}

func TestPracticeDelayBoundary(t *testing.T) {
	for _, pre := range []bool{true, false} {
		fx := FX{Delay: Delay{Enabled: true, Sync: "1/4", TimeMS: 10, Pre: pre, Feedback: .2, Mix: .5}}
		render := func(block int) []float32 {
			m := fxProcessor(t, fx)
			x := tone(120000)
			right := make([]float32, block)
			for i := 0; i < len(x); i += block {
				j := min(i+block, len(x))
				if i >= 74003 {
					if ok, _ := m.ProcessStereoGeneration(x[i:j], right[:j-i], x[i:j], 0); !ok {
						t.Fatal("session")
					}
					continue
				}
				tempo := PracticeTempo{BPM100: 9000, ChangeAt: 37001 - i, Next100: 9600}
				if i >= 37001 {
					tempo = PracticeTempo{BPM100: 9600, ChangeAt: 74003 - i}
				}
				if ok, _, _ := m.BeginPlayback().ProcessPracticeGuitar(x[i:j], right[:j-i], 0, tempo); !ok {
					t.Fatal("practice")
				}
			}
			return x
		}
		if want := render(127); !slices.Equal(want, render(512)) || !slices.Equal(want, render(2048)) {
			t.Fatal("different echoes across split blocks", pre)
		}
	}
}

func TestPracticeStereoChorusDelay(t *testing.T) {
	// Opposite chorus taps at frame 12000 must both repeat 32000 frames
	// later at 90 BPM, even though the session tempo is 120 BPM.
	for _, block := range []int{127, 512} {
		m := fxProcessor(t, FX{
			Chorus: Chorus{Enabled: true, Rate: 1, Depth: 100, Mix: 1, Width: 100},
			Delay:  Delay{Enabled: true, Sync: "1/4", TimeMS: 10, Mix: 1},
		})
		m.SetDelayTempo(120)
		l, r := make([]float32, 44001), make([]float32, 44001)
		l[12000-960], l[12000-192] = .25, .75
		for i := 0; i < len(l); i += block {
			end := min(i+block, len(l))
			if ok, muted, _ := m.BeginPlayback().ProcessPracticeGuitar(l[i:end], r[i:end], 0, PracticeTempo{BPM100: 9000}); !ok || muted {
				t.Fatal("render")
			}
		}
		if l[44000] != .25 || r[44000] != .75 {
			t.Fatal(block, l[44000], r[44000])
		}
	}
}
