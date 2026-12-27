package tuner

import (
	"math"
	"math/rand/v2"
	"testing"
)

func signal(hz, phase, decay float64) [Window]float32 {
	var x [Window]float32
	rng := rand.New(rand.NewPCG(42, 17))
	for i := range x {
		s := float64(i) / 48000
		a := phase + 2*math.Pi*hz*s
		y := math.Sin(a)
		if decay != 0 {
			y += .45*math.Sin(2*a) + .23*math.Sin(3*a) + .15*math.Sin(5*a)
		}
		x[i] = float32(.075 * y * math.Exp(-decay*s))
		if hz < 0 {
			x[i] = float32(rng.Float64() - .5)
		}
	}
	return x
}

func TestPitch(t *testing.T) {
	for _, decay := range []float64{0, 7, 20} {
		total, valid := 0, 0
		worst := 0.
		for i, m := range []int{38, 40, 45, 50, 55, 59, 64} {
			for _, c := range []float64{-20, -10, 0, 10, 20} {
				for _, phase := range []float64{0, .7, 1.6, 3.9} {
					total++
					hz := 440 * math.Exp2((float64(m-69)+c/100)/12)
					x := signal(hz, phase, decay)
					p := Detect(&x)
					if p.Hz == 0 {
						continue
					}
					valid++
					if p.Note != []string{"D2", "E2", "A2", "D3", "G3", "B3", "E4"}[i] {
						t.Fatalf("%v for %g", p, hz)
					}
					worst = max(worst, math.Abs(p.Cents-c))
				}
			}
		}
		t.Logf("decay=%g detected=%d/%d max=%.4f cents", decay, valid, total, worst)
		if valid != total || worst > 5 || decay == 0 && worst > 1 {
			t.Fail()
		}
	}
}

func TestPitchInvalid(t *testing.T) {
	for _, hz := range []float64{0, -1, 40, 50, 59, 1500, 3000} {
		x := signal(hz, 0, 0)
		if p := Detect(&x); p.Hz != 0 {
			t.Errorf("%g: %v", hz, p)
		}
	}
	for _, scale := range []float32{0, .0001} {
		x := signal(440, 0, 0)
		for i := range x {
			x[i] = 1 + scale*x[i]
		}
		if Detect(&x).Hz != 0 {
			t.Error(scale)
		}
	}
	for _, v := range []float32{float32(math.NaN()), float32(math.Inf(-1))} {
		x := signal(440, 0, 0)
		x[Window-1] = v
		if Detect(&x).Hz != 0 {
			t.Error(v)
		}
	}
}

func TestNoteBoundary(t *testing.T) {
	for _, c := range []float64{-50.01, -49.99, 49.99, 50.01} {
		p := PitchAt(440*math.Exp2(c/1200), DefaultA4)
		want, offset := "A4", c
		if c > 50 {
			want, offset = "A#4", c-100
		}
		if c < -50 {
			want, offset = "G#4", c+100
		}
		if p.Note != want || math.Abs(p.Cents-offset) > 1e-6 {
			t.Error(p)
		}
	}
}

func BenchmarkPitch(b *testing.B) {
	for name, hz := range map[string]float64{"low": 73.42, "high": 1390, "edge": 1400, "noise": -1, "silent": 0} {
		b.Run(name, func(b *testing.B) {
			x := signal(hz, 0, 0)
			for b.Loop() {
				Detect(&x)
			}
		})
	}
}

func TestLagDifferences(t *testing.T) {
	x := signal(-1, 0, 0)
	var g lagGroup
	for lag := 1; lag <= maxLag; lag++ {
		var want float64
		for i, v := range x[:comparison] {
			d := float64(v) - float64(x[i+lag])
			want += d * d
		}
		if got := g.difference(&x, lag); got != want {
			t.Fatalf("lag %d: got %g, want %g", lag, got, want)
		}
	}
}

func BenchmarkPitchOctave(b *testing.B) {
	x, y := signal(110, 0, 0), signal(220, 0, 0)
	for i := range x {
		x[i] = .1*x[i] + y[i]
	}
	for b.Loop() {
		Detect(&x)
	}
}

func TestPitchOctave(t *testing.T) {
	for _, phase := range []float64{0, .7, 1.6, 3.9} {
		for _, tc := range []struct {
			ratio float32
			want  float64
		}{{0, 220}, {.05, 220}, {.08, 110}, {.1, 110}, {.2, 110}} {
			x, y := signal(110, phase, 0), signal(220, 0, 0)
			if tc.ratio == 0 {
				y = signal(220, phase, 0)
			}
			for i := range x {
				x[i] = tc.ratio*x[i] + y[i]
			}
			if p := Detect(&x); math.Abs(p.Hz-tc.want) > .5 {
				t.Errorf("phase=%g ratio=%g: got %v, want %g Hz", phase, tc.ratio, p, tc.want)
			}
		}
	}
}

func TestPitchOctaveLowerBoundary(t *testing.T) {
	for _, tc := range []struct{ hz, want float64 }{{59, 118}, {59.99, 119.98}, {60, 60}, {60.01, 60.01}, {64, 64}, {64.99, 64.99}, {65, 65}, {65.01, 65.01}} {
		x, y := signal(tc.hz, 0, 0), signal(2*tc.hz, 0, 0)
		for i := range x {
			x[i] = .1*x[i] + y[i]
		}
		if p := Detect(&x); math.Abs(p.Hz-tc.want) > .5 {
			t.Errorf("got %v, want %g Hz", p, tc.want)
		}
	}
}

func TestPitchModestRelativeImprovement(t *testing.T) {
	// The second valley improves by about 0.015, but less than half.
	x, a, b := signal(220, 0, 0), signal(110, 0, 0), signal(165, 0, 0)
	for i := range x {
		x[i] += .12*a[i] + .10*b[i]
	}
	if p := Detect(&x); p.Note != "A3" {
		t.Errorf("got %v, want A3", p)
	}
}

// Characterize an ambiguous chord without requiring a particular note.
func TestPitchLimits(t *testing.T) {
	x, y := signal(110, 0, 0), signal(164.81, 0, 0)
	for i := range x {
		x[i] += y[i]
	}
	t.Log("chord", Detect(&x))
}

// A half-sample period puts only the doubled period on the sample grid.
func TestPitchFractionalPeriod(t *testing.T) {
	for _, period := range []float64{34.5, 40.5, 50.5} {
		hz := 48000 / period
		for _, phase := range []float64{0, .7, 1.6, 3.9} {
			x := signal(hz, phase, 0)
			for i := range x {
				a := 2*math.Pi*float64(i)/period + phase
				x[i] += float32(.075 * (.6*math.Sin(3*a) + .4*math.Sin(5*a)))
			}
			if p := Detect(&x); math.Abs(p.Hz-hz) > .5 {
				t.Errorf("period=%g phase=%g: got %v, want %g Hz", period, phase, p, hz)
			}
		}
	}
}

func TestPitchRange(t *testing.T) {
	// Include decaying harmonics: the unnormalized difference can place
	// their first valley inside the range just below 60 Hz.
	for _, decay := range []float64{0, 7, 20} {
		for _, hz := range []float64{
			59.85, 59.95, 59.999, 59.999999, 60, 60.001, 60.01,
			64.85, 64.95, 64.999, 64.999999, 65, 65.001, 65.01,
			1399.9, 1399.999, 1400, 1400.000001, 1400.001, 1401,
		} {
			for _, phase := range []float64{0, 3 * math.Pi / 32, .7, 1.6, 3.9} {
				x := signal(hz, phase, decay)
				p := Detect(&x)
				if hz < 60 || hz > 1400 {
					if p != (Pitch{}) {
						t.Errorf("%g Hz phase=%g decay=%g: got %v outside range", hz, phase, decay, p)
					}
				} else if !(p.Hz >= 60 && p.Hz <= 1400 && math.Abs(p.Hz-hz) <= .05) {
					t.Errorf("%g Hz phase=%g decay=%g: got %v", hz, phase, decay, p)
				}
			}
		}
	}
}

func TestNearDouble(t *testing.T) {
	for _, tc := range []struct {
		first, period float64
		want          bool
	}{
		{200, 395.99, false},
		{200, 396, true},
		{200, 404, true},
		{200, 404.01, false},
		{200, 600, false},
		{401, 802, false}, // Exactly double but below 60 Hz.
	} {
		if nearDouble(tc.first, tc.period) != tc.want {
			t.Errorf("first=%g period=%g want %t", tc.first, tc.period, tc.want)
		}
	}
}

func TestPitchOctaveAtEdges(t *testing.T) {
	for _, tc := range []struct{ hz, ratio, decay, want float64 }{
		{60, .2, 0, 60}, {60.1, .1, 7, 60.1}, {65, .2, 0, 65},
		{65.1, .1, 7, 65.1},
		{697.8, .1, 0, 697.8},
		{698, .1, 0, 698},
		{699.99, .1, 7, 699.99},
		{700, .1, 0, 700},
		{700, .2, 20, 700},
		{700, .05, 0, 1400},
		{700.001, .1, 0, 0}, // First valley outside the detection range.
	} {
		for j := range 8 {
			phase := float64(j) * math.Pi / 4
			x := octaveSignal(tc.hz, tc.ratio, tc.decay, phase)
			if p := Detect(&x); !(math.Abs(p.Hz-tc.want) <= .2) {
				t.Errorf("%+v phase=%g: got %v", tc, phase, p)
			}
		}
	}
}

// Exercise both sides of the transition between raw and refined periods.
func TestPitchEdgeWindow(t *testing.T) {
	for _, hz := range []float64{60.17, 60.19, 60.23, 60.25, 65.19, 65.20, 1395.7, 1395.9} {
		for _, decay := range []float64{0, 7, 20} {
			x := signal(hz, .7, decay)
			if p := Detect(&x); !(math.Abs(p.Hz-hz) <= .2) {
				t.Errorf("%g Hz decay=%g: got %v", hz, decay, p)
			}
		}
	}
}

// The raw minimum is one sample later than the CMNDF minimum, and
// decay leaves the second valley just above half the first one's depth.
func TestPitchKeepShiftedFirstValley(t *testing.T) {
	x := octaveSignal(65.1, .2, 20, math.Pi)
	if p := Detect(&x); !(math.Abs(p.Hz-130.2) < 1) {
		t.Errorf("got %v, want the first valley near 130 Hz", p)
	}
}

func octaveSignal(hz, ratio, decay, phase float64) [Window]float32 {
	var x [Window]float32
	for i := range x {
		s := float64(i) / 48000
		a := 2 * math.Pi * hz * s
		x[i] = float32(.075 * math.Exp(-decay*s) * (ratio*math.Sin(a+phase) + math.Sin(2*a)))
	}
	return x
}

func TestPitchReference(t *testing.T) {
	for _, tc := range []struct {
		a4    int
		hz    float64
		note  string
		midi  int
		cents float64
	}{
		{442, 442, "A4", 69, 0},
		{442, 440, "A4", 69, -7.9},
		{432, 108, "A2", 45, 0},
		{430, 430, "A4", 69, 0},
		{450, 450, "A4", 69, 0},
	} {
		p := PitchAt(tc.hz, tc.a4)
		if p.Note != tc.note || p.Hz != tc.hz || math.Round(p.Cents*10)/10 != tc.cents || p.Cents != CentsFrom(tc.hz, tc.a4, tc.midi) {
			t.Errorf("%+v: got %+v", tc, p)
		}
	}
	for _, hz := range []float64{0, -1, math.NaN(), math.Inf(1)} {
		if p := PitchAt(hz, 440); p != (Pitch{}) {
			t.Errorf("%g: %v", hz, p)
		}
	}
}

func TestPitchWhiteNoise(t *testing.T) {
	for _, snr := range []float64{20, 12} {
		rng := rand.New(rand.NewPCG(23, 17))
		sigma := .075 * math.Pow(10, -snr/20) / math.Sqrt2
		outside, total := 0, 0
		for _, note := range []int{38, 40, 45, 50, 55, 59, 64} {
			for _, c := range []float64{-10, 0, 10} {
				hz := 440 * math.Exp2((float64(note-69)+c/100)/12)
				for i := range 8 {
					x := signal(hz, float64(i)*math.Pi/4, 0)
					for j := range x {
						x[j] += float32(sigma * rng.NormFloat64())
					}
					raw := x
					r := Analyze(&x)
					if x != raw || r.Level != Present || !(r.Hz > 0) {
						t.Fatalf("SNR %g Hz %g: %+v", snr, hz, r)
					}
					if math.Abs(1200*math.Log2(r.Hz/hz)) > 3 {
						outside++
					}
					total++
				}
			}
		}
		t.Logf("SNR %g dB: %d/%d errors over 3 cents", snr, outside, total)
		if (snr == 20 && outside != 0) || outside*10 > total {
			t.Error("expected all 20 dB and at least 90% of 12 dB estimates within 3 cents")
		}
	}
}

func TestPitchLockedCandidate(t *testing.T) {
	for _, tc := range []struct {
		harmonic int
		strength float64
	}{{2, .05}, {3, .15}} {
		h := tc.harmonic
		for _, strength := range []float64{0, tc.strength} {
			total, bad := 0, 0
			for _, note := range []int{38, 39, 40, 44, 45, 49, 50, 54, 55, 58, 59, 63, 64} {
				for _, c := range []float64{-10, -4, 0, 4, 10} {
					f := 440 * math.Exp2((float64(note-69)+c/100)/12)
					for i := range 12 {
						var x [Window]float32
						for j := range x {
							a := 2*math.Pi*f*float64(j)/48000 + float64(i)*math.Pi/6
							x[j] = float32(.1 * (strength*math.Sin(a) + math.Sin(float64(h)*a)))
						}
						r := Analyze(&x)
						total++
						if strength == 0 && r.Candidate != 0 || strength != 0 && !(math.Abs(1200*math.Log2(r.Candidate/f)) <= 3) {
							if bad < 2 {
								t.Logf("f %.2f got %+v", f, r)
							}
							bad++
						}
					}
				}
			}
			t.Logf("harmonic %d strength %.2f failures %d/%d", h, strength, bad, total)
			if bad != 0 {
				t.Fail()
			}
		}
	}
}

func TestDropCReference(t *testing.T) {
	for _, a4 := range []int{MinA4, DefaultA4, MaxA4} {
		for _, cents := range []float64{-100, -30, 0, 30, 100} {
			hz := float64(a4) * math.Exp2(-33.0/12+cents/1200)
			for _, decay := range []float64{0, 7, 20} {
				x := signal(hz, .7, decay)
				if p := Detect(&x); !(math.Abs(CentsFrom(p.Hz, a4, 36)-cents) < 1) {
					t.Errorf("A4=%d offset=%g decay=%g got %v", a4, cents, decay, p)
				}
			}
		}
	}
}
