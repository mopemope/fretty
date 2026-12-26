package practice

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"
)

func TestPracticeFollow(t *testing.T) {
	tr := testTrack()
	s := Default(tr.Len(), 120)
	s.Speed, s.Loop, s.Step = 75, true, 5
	var player Player
	start := func() {
		plan, err := tr.Prepare(t.Context(), s, 0)
		if err != nil {
			t.Fatal(err)
		}
		player.Start(plan)
	}
	start()
	if player.Block().Tempo().BPM100 != 0 {
		t.Fatal("opted in by default")
	}
	s.FollowDelay = true
	start()
	mix := func(n int) { player.Mix(make([]float32, n), make([]float32, n)) }
	mix(64000 - 15)
	b := player.Block()
	if v := b.Tempo(); v.BPM100 != 9000 || v.ChangeAt != 15 || v.Next100 != 9600 {
		t.Fatal(v)
	}
	mix(32)
	if v := player.Block().Tempo(); v.BPM100 != 9600 || v.ChangeAt != 60000-17 {
		t.Fatal(v)
	}
	player.TogglePause()
	if player.Block().Tempo().BPM100 != 0 {
		t.Fatal("paused delay")
	}
	player.TogglePause()
	if player.Block().Tempo().BPM100 != 9600 {
		t.Fatal("lost speed")
	}
	player.Stop()
	if player.Block().Tempo().BPM100 != 0 {
		t.Fatal("stopped delay")
	}
	s.Loop, s.Step, s.CountIn = false, 0, true
	start()
	if v := player.Block().Tempo(); v.ChangeAt != 64000+128000 || v.Next100 != 0 {
		t.Fatal(v)
	}
	mix(64000 + 128000)
	if player.Block().Tempo().BPM100 != 0 {
		t.Fatal("finished delay")
	}
}

func TestPracticeCache(t *testing.T) {
	tr := testTrack()
	s := Default(tr.Len(), 120)
	s.Speed, s.Loop, s.Step = 75, true, 5
	a, err := tr.Prepare(t.Context(), s, 1000)
	if err != nil {
		t.Fatal(err)
	}
	b, err := tr.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	if a == b || a.pos == b.pos || &a.passes[0].offsets[0] != &b.passes[0].offsets[0] {
		t.Fatal("reused cursor or recomputed offsets")
	}
	for i := 1; i <= cacheSlots+2; i++ {
		s.A = i
		v, err := tr.Prepare(t.Context(), s, 0)
		if err != nil || v.passes[0].offsets[0] != i {
			t.Fatal("wrong interval", i, err)
		}
	}
	if len(tr.cache.entries) != cacheSlots || a.passes[0].offsets[0] != 0 {
		t.Fatal("cache limit or mutation")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := tr.Prepare(ctx, s, 0); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestPracticeBackground(t *testing.T) {
	src := testTrack()
	tr := &Track{left: slices.Repeat(src.left, 6), right: slices.Repeat(src.right, 6)}
	s := Default(tr.Len(), 120)
	s.Speed, s.Step, s.Loop, s.FollowDelay = 75, 5, true, true
	plan, err := tr.Prepare(t.Context(), s, tr.Len()-1)
	if err != nil || plan.ready.Load() != 1 {
		t.Fatal(err)
	}
	var p Player
	tr.cache.mu.Lock() // hold the worker until after the callback crosses the loop
	p.Start(plan)
	var l, r [128]float32
	p.Mix(l[:], r[:])
	tr.cache.mu.Unlock()
	if v := p.Status(); v.Speed != 75 || v.Lap != 2 {
		t.Fatal("late pass", v)
	}
	for deadline := time.Now().Add(5 * time.Second); int(plan.ready.Load()) != len(plan.passes); {
		if time.Now().After(deadline) {
			t.Fatal("preparation incomplete")
		}
		p.Mix(l[:], r[:])
		time.Sleep(time.Millisecond)
	}
	if p.Block().Tempo().Next100 != 9600 {
		t.Fatal("next pass unavailable")
	}
	if n := testing.AllocsPerRun(200, func() { p.Mix(l[:], r[:]) }); n != 0 {
		t.Fatal("allocs", n)
	}
	p.Stop()
	again, err := tr.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	tr.cache.mu.Lock()
	p.Start(again)
	p.Stop()
	tr.cache.mu.Unlock()
	if p.Status() != (Status{}) {
		t.Fatal("resurrected playback")
	}
}
