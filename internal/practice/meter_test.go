package practice

import "testing"

func TestMixAdvice(t *testing.T) {
	tr := testTrack()
	for i := range tr.left {
		tr.left[i], tr.right[i] = .4, -.8
	}
	s := Default(tr.Len(), 120)
	s.Volume = 0
	plan, err := tr.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	var p Player
	p.Start(plan)
	l, r := make([]float32, Rate/2), make([]float32, Rate/2)
	for j := range 2 {
		for i := range l {
			l[i], r[i] = .7, -.65
			if j == 1 && i < 240 {
				l[i], r[i] = 0, 0
			}
		}
		for start := 0; start < len(l); start += 113 {
			end := min(len(l), start+113)
			p.Mix(l[start:end], r[start:end])
		}
		v := p.Status()
		// The right channel limits first, but the left guitar peak
		// determines the conservative shared gain. Count each frame once.
		want := len(l) - 42
		if j == 1 {
			want = 0
		}
		if !v.Limited || v.Mix.Frames != len(l) || v.Mix.LimitedFrames != want || v.Mix.FreePercent != 30 || v.Mix.TrackDB != -9 || v.Mix.LowerGuitar {
			t.Fatal(j, v)
		}
		// A ramp still limits at first. Use a quiet gap for the change.
		p.SetVolume(v.Mix.TrackDB)
	}
}

func TestMixShortWindow(t *testing.T) {
	var m mixMeter
	m.observe(1, .6, 0, .4, false)
	m.publish()
	if v := m.snapshot(); !v.LowerGuitar || v.LimitedFrames != 0 || v.Frames != 1 {
		t.Fatal(v)
	}
	m.observe(.5, 0, 0, 1.2, true)
	m.publish()
	if v := m.snapshot(); v.LowerGuitar || v.TrackDB != -8 || v.LimitedFrames != 1 {
		t.Fatal(v)
	}
	m.observe(0, 0, 0, 0, false)
	m.publish()
	if v := m.snapshot(); v != (MixStatus{Frames: 1, FreePercent: 100}) {
		t.Fatal(v)
	}
}
