package toneplan

import (
	"math"
	"testing"
)

func TestOfflineLevels(t *testing.T) {
	// At 1 kHz the stereo sine level in LUFS closely follows its peak dBFS.
	// Allow 0.1 LU for filter response and startup.
	x := make([]float32, 48000)
	for i := range x {
		x[i] = float32(.1 * math.Sin(2*math.Pi*1000*float64(i)/48000))
	}
	var a, b levelMeter
	a.add(x, x)
	for i := 0; i < len(x); i += 37 {
		y := x[i:min(i+37, len(x))]
		b.add(y, y)
	}
	l, p := a.finish()
	m, q := b.finish()
	if l == nil || m == nil || math.Abs(*l+20) > .1 || *m != *l || p != q {
		t.Fatal(l, m, p, q)
	}
	var quiet levelMeter
	clear(x)
	quiet.add(x, x)
	if l, p := quiet.finish(); l != nil || p != 0 {
		t.Fatal(l, p)
	}
	// Sample values of +/-0.8 conceal a 12 kHz sine peaking above unity.
	for i := range x {
		x[i] = .8
		if i%4 >= 2 {
			x[i] = -.8
		}
	}
	var short levelMeter
	short.add(x[:19199], x[:19199])
	if l, p := short.finish(); l != nil || p <= 1 {
		t.Fatal(l, p)
	}
}

func TestLoudnessGate(t *testing.T) {
	// -80 LUFS is below the absolute gate, -40 below the relative gate.
	power := func(l float64) float64 { return math.Pow(10, (l+.691)/10) }
	got := integrated([]float64{power(-20), power(-40), power(-80)})
	if got == nil || math.Abs(*got+20) > 1e-6 {
		t.Fatal(got)
	}
	if integrated([]float64{power(-80)}) != nil {
		t.Fatal("below absolute gate")
	}
}

func TestMatchLoudness(t *testing.T) {
	rows := []Comparison{
		{Measurement: Measurement{LUFS: new(-20.), TruePeak: 2}},
		{Measurement: Measurement{LUFS: new(-14.), TruePeak: .8}},
		{},
	}
	MatchLoudness(rows)
	if rows[2].Trim != nil {
		t.Fatal("matched silence")
	}
	for i, r := range rows[:2] {
		if r.Trim == nil || *r.Trim > 0 || math.Abs(*r.Trim+20*math.Log10(2)+6*float64(i)) > 1e-9 {
			t.Fatal(r)
		}
	}
}
