package practice

import "testing"

func TestPracticeTargetAndMeter(t *testing.T) {
	track := testTrack()
	s := Default(track.Len(), 120)
	s.Loop, s.Speed, s.Step, s.Target = true, 80, 10, 95
	s.CountIn = true
	for meter, length := range map[string]int{"": 120000, "3/4": 90000, "6/8": 90000} {
		s.Meter = meter
		p, err := track.Prepare(t.Context(), s, 0)
		if err != nil || len(p.passes) != 3 || p.passes[2].speed != 95 || len(p.lead) != length {
			t.Fatal(meter, err)
		}
		if meter == "6/8" && (p.lead[15000] == 0 || p.lead[45000] != p.lead[0]) {
			t.Fatal("six eighth notes")
		}
	}
	s.Target = 75
	if s.Valid(track.Len()) {
		t.Fatal("invalid target")
	}
}
