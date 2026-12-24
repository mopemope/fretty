package toneplan

import "testing"

func TestBlindVote(t *testing.T) {
	a := steppedDI()
	b := make([]float32, len(a))
	for i, x := range a {
		b[i] = x * 2
	}
	tracks := [2][2][]float32{{a, a}, {b, b}}
	if vote := BlindVote(tracks); vote != [4]int{} {
		t.Fatal("level changed preference", vote)
	}
	for i := range b {
		if i%2 == 0 {
			b[i] *= -1
		}
	}
	v := BlindVote(tracks)
	tracks[0], tracks[1] = tracks[1], tracks[0]
	if v[0] != 1 || v[2] != -1 || v.Reverse() != BlindVote(tracks) {
		t.Fatal(v)
	}
}
