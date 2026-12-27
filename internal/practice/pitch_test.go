package practice

import (
	"context"
	"math"
	"testing"
)

func TestTransposeLoop(t *testing.T) {
	tr := &Track{left: make([]float32, 2*Rate), right: make([]float32, 2*Rate)}
	for i := range tr.left {
		tr.left[i] = .5 * float32(math.Sin(2*math.Pi*440*float64(i)/Rate))
		tr.right[i] = -tr.left[i]
	}
	s := Default(tr.Len(), 120)
	s.A, s.B, s.Loop = Rate/2, 3*Rate/2, true
	for _, shift := range []int{-6, 1, 6} {
		s.Transpose = shift
		plan, err := tr.Prepare(t.Context(), s, 0)
		if err != nil {
			t.Fatal(err)
		}
		seek, err := tr.Prepare(t.Context(), s, s.A+42)
		if err != nil || seek.track != plan.track || seek.snapshot().Frame != s.A+42 {
			t.Fatal("seek/cache", err)
		}
		var p Player
		p.Start(plan)
		l, r := make([]float32, Rate), make([]float32, Rate)
		p.Mix(l, r)
		crossings := 0
		for i, x := range l {
			if x != -r[i] {
				t.Fatal("phase", i)
			}
			if i > 0 && x > 0 && l[i-1] <= 0 {
				crossings++
			}
		}
		if math.Abs(float64(crossings)-440*math.Exp2(float64(shift)/12)) > 2 {
			t.Fatal(shift, crossings)
		}
		if v := p.Stop(); v.Frame != s.A || v.Lap != 2 || l[0] != 0 || l[Rate-1] != 0 {
			t.Fatal("boundary", v)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := tr.Prepare(ctx, s, 0); err != context.Canceled {
		t.Fatal(err)
	}
	s.Transpose = 7
	if s.Valid(tr.Len()) {
		t.Fatal("shift")
	}
	s.Transpose, s.B = 1, 31*Rate
	if s.Valid(s.B) {
		t.Fatal("too long")
	}
	s.B, s.Loop = tr.Len(), false
	if s.Valid(s.B) {
		t.Fatal("no loop")
	}
}

func TestTransposeAttacks(t *testing.T) {
	samples := make([]float32, Rate)
	for _, at := range []int{6000, 18000, 30000, 42000} {
		for j := range 1200 {
			samples[at+j] = float32(math.Exp(-float64(j)/300) * math.Cos(float64(j)*.1))
		}
	}
	tr := &Track{left: samples, right: samples}
	for _, shift := range []int{-6, 6} {
		out, err := tr.transpose(t.Context(), 0, Rate, shift)
		if err != nil {
			t.Fatal(err)
		}
		for i := range 4 {
			peak := float32(0)
			for j, v := range out.left[i*12000 : (i+1)*12000] {
				if j < 4500 || j > 8500 {
					if math.Abs(float64(v)) > .1 {
						t.Fatal("unexpected attack", shift, i, j, v)
					}
					continue
				}
				peak = max(peak, v)
			}
			if peak < .3 {
				t.Fatal("lost attack", shift, i, peak)
			}
		}
	}
}

func TestTransposeRampPosition(t *testing.T) {
	samples := make([]float32, Rate)
	tr := &Track{left: samples, right: samples}
	s := Default(tr.Len(), 120)
	s.A, s.B, s.Loop = Rate/4, 3*Rate/4, true
	s.Speed, s.Step, s.Transpose, s.FollowDelay = 75, 5, -3, true
	plan, err := tr.Prepare(t.Context(), s, s.A+3000)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	defer p.Stop()
	if tempo := p.Block().Tempo(); tempo.ChangeAt != 28000 || tempo.BPM100 != 9000 || tempo.Next100 != 9600 {
		t.Fatal(tempo)
	}
	left, right := make([]float32, 28000+500), make([]float32, 28000+500)
	p.Mix(left, right)
	if v := p.Status(); v.Lap != 2 || v.Frame != s.A+400 || v.Speed != 80 {
		t.Fatal(v)
	}
}
