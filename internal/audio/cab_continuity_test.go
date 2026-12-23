package audio

import (
	"bytes"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func TestDelayedCabContinuity(t *testing.T) {
	const delay = 2048
	for _, stageOnly := range []bool{false, true} {
		s := delayedRig(t, delay+1)
		s.Blocks = s.Blocks[1:]
		s.Blocks[0].Bypass = stageOnly
		old := prepared(t, s)
		r, err := newRoute(1, 0, 128, old)
		if err != nil {
			t.Fatal(err)
		}
		old.SetMuted(false)
		in, out := bytes.Repeat(pcm(.25), 128), make([]byte, 128*8)
		want := bytes.Repeat(pcm(.25, .25), 128)
		for range delay / 128 {
			r.data(out, in, 128)
		}
		if stageOnly {
			e := old.Settings()
			e.Blocks[0].Bypass = false
			if err := old.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
		} else {
			next := prepared(t, s)
			if r.startFade(t.Context(), old, next) == nil {
				t.Fatal("fade")
			}
			r.pending.Load().deadline = time.Second
		}
		for i := range 32 {
			r.data(out, in, 128)
			if !bytes.Equal(out, want) {
				t.Fatal("gap", stageOnly, i)
			}
		}
		if r.pending.Load() != nil {
			t.Fatal("handoff")
		}
	}
}

func TestMuteDropsIRHistory(t *testing.T) {
	for _, n := range []int{300, 4096, 24001} {
		s := roomRig(t, n, 1)
		if n <= 4096 {
			s.Blocks[2].Role = "cab"
		}
		m := prepared(t, s)
		m.SetMuted(false)
		var l, r [128]float32
		l[127] = .5
		run := func() {
			if ok, _ := m.ProcessStereoGeneration(l[:], r[:], l[:], 0); !ok {
				t.Fatal("fault")
			}
		}
		run()
		m.SetMuted(true)
		clear(l[:])
		run()
		m.SetMuted(false)
		for i := 0; i < n; i += 128 {
			run()
			if l != [128]float32{} || r != [128]float32{} {
				t.Fatal("stale IR", n, i)
			}
		}
	}
}

func TestCabWarmupPaths(t *testing.T) {
	s := alignedRig(t)
	pre := delayedRig(t, 8).Blocks[1]
	pre.ID = "pre"
	s.Blocks = append([]dsp.Block{pre}, s.Blocks...)
	post := delayedRig(t, 10).Blocks[1]
	post.ID, post.Branch = "last", "post"
	s.Blocks = append(s.Blocks, post)
	m := prepared(t, s)
	if got := m.WarmupSamples(); got != 7+17+9 {
		t.Fatal(got)
	}
	e := m.Settings()
	e.Blocks[0].Bypass = true
	e.Blocks[len(s.Blocks)-1].Mix = 0
	if err := m.UpdateEffects(e); err != nil {
		t.Fatal(err)
	}
	if got := m.WarmupSamples(); got != 17 {
		t.Fatal(got)
	}
}
