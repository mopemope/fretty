package practice

import (
	"slices"
	"testing"
)

func TestTakes(t *testing.T) {
	track := testTrack()
	s := Default(track.Len(), 120)
	s.A, s.B, s.Speed, s.CountIn, s.Loop = 19, 18033, 75, true, true
	plan, takes, err := track.PrepareTakes(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	n := (100*(s.B-s.A) + s.Speed/2) / s.Speed
	if takes.Frames() != n || len(plan.lead) == 0 {
		t.Fatal(n)
	}
	var p Player
	p.Start(plan)
	lead := len(plan.lead)
	stop := lead + 3*n
	for i := 0; i < stop+512; {
		size := []int{257, 1, 511, 36}[i%4]
		l, r := make([]float32, size), make([]float32, size)
		for j := range l {
			l[j] = float32(i+j) / 1e6
			r[j] = -l[j]
		}
		block := p.Block()
		block.Capture(l, r)
		block.Mix(l, r)
		if !block.Commit() {
			t.Fatal("discarded")
		}
		i += size
		if takes.Count() != min(3, max(0, (i-lead)/n)) {
			t.Fatal(i, takes.Count())
		}
		if i > stop && (!slices.Equal(l[max(0, size+stop-i):], make([]float32, min(i-stop, size))) || p.Status().Playing) {
			t.Fatal("live leak after loop")
		}
	}
	for lap := range 3 {
		audio := takes.Audio(lap)
		if len(audio[0]) != n {
			t.Fatal(lap)
		}
		for i, x := range audio[0] {
			if x != float32(lead+lap*n+i)/1e6 || audio[1][i] != -x {
				t.Fatal(lap, i, x)
			}
		}
	}
	if takes.Listen(3) != nil {
		t.Fatal("unavailable lap")
	}
}

func TestTakeLimitsAndStop(t *testing.T) {
	track := testTrack()
	s := Default(track.Len(), 120)
	if _, _, err := track.PrepareTakes(t.Context(), s); err == nil {
		t.Fatal("no loop")
	}
	s.Loop, s.Speed, s.Step = true, 75, 5
	if _, _, err := track.PrepareTakes(t.Context(), s); err == nil {
		t.Fatal("ramp")
	}
	long := &Track{left: make([]float32, 16*Rate)}
	s.Step, s.Speed, s.B = 0, 50, long.Len()
	if _, _, err := long.PrepareTakes(t.Context(), s); err == nil {
		t.Fatal("over 30s")
	}
	s = Default(track.Len(), 120)
	s.Loop = true
	plan, takes, err := track.PrepareTakes(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	l, r := make([]float32, Rate), make([]float32, Rate)
	b := p.Block()
	b.Capture(l, r)
	b.Mix(l, r)
	if !b.Commit() || takes.Count() != 1 {
		t.Fatal("first lap")
	}
	b = p.Block()
	b.Capture(l, r)
	b.Mix(l, r)
	p.Stop()
	if b.Commit() || takes.Count() != 1 || takes.Listen(1) != nil {
		t.Fatal("published after stop")
	}
}

func TestTakeConcurrentStop(t *testing.T) {
	track := testTrack()
	s := Default(track.Len(), 120)
	s.Loop = true
	plan, takes, err := track.PrepareTakes(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	done := make(chan struct{})
	halfway := make(chan struct{})
	go func() {
		defer close(done)
		left, right := make([]float32, 512), make([]float32, 512)
		for i := 0; i < 3*Rate; i += 512 {
			for j := range left {
				left[j] = float32(i + j)
				right[j] = -left[j]
			}
			b := p.Block()
			b.CaptureInput(left)
			b.Capture(left, right)
			b.Mix(left, right)
			b.Commit()
			if i == 100*512 {
				close(halfway)
			}
		}
	}()
	<-halfway
	p.Stop()
	count := takes.Count()
	takes.Timing(0, 1)
	for i, v := range takes.Audio(0)[0] {
		if v != float32(i) {
			t.Fatal(i, v)
		}
	}
	<-done
	if count < 1 || takes.Count() != count {
		t.Fatal(count, takes.Count())
	}
}
