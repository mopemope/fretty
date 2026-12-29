package practice

import (
	"math"
	"testing"
)

func TestPickTiming(t *testing.T) {
	track := testTrack()
	s := Default(track.Len(), 120)
	s.Speed, s.Loop, s.CountIn = 50, true, true
	plan, takes, err := track.PrepareTakes(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	lead := len(plan.lead)
	n := takes.Frames()
	raw := make([]float32, lead+3*n+150)
	// Count-in and the backing must not appear as picks. A quarter lasts
	// 1000 ms at 50%. First two picks have +10 and -10 ms after 20 ms RTT.
	for _, i := range []int{0, lead + 30*48, lead + 1010*48, lead + n + 520*48, lead + 2*n + 20*48} {
		for j := range 4800 {
			raw[i+j] = float32(.15 * math.Cos(2*math.Pi*110*float64(j)/Rate))
		}
	}
	for i := 0; i < len(raw); {
		size := min(257, len(raw)-i)
		b := p.Block()
		b.CaptureInput(raw[i : i+size])
		l, r := make([]float32, size), make([]float32, size)
		b.Capture(l, r)
		b.Mix(l, r)
		if !b.Commit() {
			t.Fatal("commit")
		}
		i += size
	}
	stats := takes.Timing(20, 2)
	if len(stats[0].Hits) != 2 || len(stats[1].Hits) != 1 || len(stats[2].Hits) != 1 {
		t.Fatal(stats)
	}
	if stats[0].Mean != 0 || stats[0].Spread != 10 || stats[0].Hits[1].Offset != -10 || stats[0].Hits[1].Frame != Rate/2 || stats[1].Mean != 0 || stats[2].Mean != 0 {
		t.Fatal(stats)
	}
	if hits := takes.Timing(100, 2)[0].Hits; len(hits) != 1 {
		t.Fatal("included pre-roll", hits)
	}
	if takes.Timing(0, 2)[0].Mean != 20 || math.Abs(takes.Timing(20, 1)[1].Mean) != 500 {
		t.Fatal("grid or compensation")
	}
}

func TestTimingBoundaries(t *testing.T) {
	track := testTrack()
	s := Default(track.Len(), 120)
	s.A, s.B, s.Loop = 123, 24134, true
	plan, takes, err := track.PrepareTakes(t.Context(), s)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	n := takes.Frames()
	x := make([]float32, 2*n)
	// An attack 5 ms into lap two belongs just before the wrap with
	// 10 ms of latency. The first lap ends inside a millisecond bin.
	x[0], x[32*48], x[n+5*48], x[n+20*48] = .0001, float32(math.Inf(1)), .2, .5
	for i := 0; i < len(x); {
		size := min(511, len(x)-i)
		b := p.Block()
		b.CaptureInput(x[i : i+size])
		l, r := make([]float32, size), make([]float32, size)
		b.Capture(l, r)
		b.Mix(l, r)
		if !b.Commit() {
			t.Fatal("commit")
		}
		i += size
	}
	p.Stop()
	raw := takes.Timing(0, 4)
	if len(raw[0].Hits) != 0 || len(raw[1].Hits) != 1 || raw[1].Mean != 5 || raw[1].Hits[0].Frame != s.A {
		t.Fatal(raw)
	}
	corrected := takes.Timing(10, 4)
	if len(corrected[0].Hits) != 1 || len(corrected[1].Hits) != 0 || corrected[0].Hits[0].Frame != s.A+24000 || math.Abs(corrected[0].Mean-(-5+11./48)) > 1e-9 {
		t.Fatal(corrected)
	}
}
