package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestChorusWidth(t *testing.T) {
	// At a quarter cycle the L tap is 20 ms old and the opposite
	// modulation is 4 ms old. Neither tap should leak between channels.
	for _, width := range []int{0, 25, 100} {
		m := fxProcessor(t, FX{Chorus: Chorus{Enabled: true, Rate: 1, Depth: 100, Mix: 1, Width: width}})
		l, r := make([]float32, 12001), make([]float32, 12001)
		l[12000-960] = .25
		l[12000-192] = .75
		if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); !ok || m.HasStereoIR() {
			t.Fatal("render")
		}
		if l[12000] != .25 || r[12000] != .25+.5*float32(width)/100 || slices.Equal(l, r) != (width == 0) {
			t.Fatal(width, l[12000], r[12000])
		}
	}
	for _, v := range []int{-1, 101} {
		if (FX{Chorus: Chorus{Rate: 1, Width: v}}).Validate() == nil {
			t.Fatal(v)
		}
	}
}

func TestChorusWidthLive(t *testing.T) {
	render := func(block int, mono bool) ([]float32, []float32) {
		m := fxProcessor(t, FX{Chorus: Chorus{Enabled: true, Rate: .5, Depth: 65, Mix: .45}, Delay: Delay{Enabled: true, TimeMS: 5, Mix: .25, Feedback: .3}})
		l := tone(16000)
		r := make([]float32, len(l))
		start := 0
		for _, step := range []struct{ end, width int }{{2000, 0}, {5000, 100}, {5153, 0}, {12000, 80}, {16000, 0}} {
			e := m.Settings()
			e.Master.Treble = 2
			e.FX.Chorus.Width = step.width
			if err := m.UpdateLiveEffects(e); err != nil {
				t.Fatal(err)
			}
			for start < step.end {
				end := min(start+block, step.end)
				x, y := l[start:end], r[start:end]
				if mono {
					if !m.Process(x, x) {
						t.Fatal("mono")
					}
				} else if ok, muted := m.ProcessStereoGeneration(x, y, x, 0); !ok || muted {
					t.Fatal("stereo")
				}
				start = end
			}
		}
		return l, r
	}
	l, r := render(512, false)
	a, b := render(73, false)
	if !slices.Equal(l, a) || !slices.Equal(r, b) || !slices.Equal(l[:2000], r[:2000]) || slices.Equal(l[3000:5000], r[3000:5000]) {
		t.Fatal("width or block dependence")
	}
	mono, _ := render(1024, true)
	for i, v := range mono {
		if v != float32((float64(l[i])+float64(r[i]))/2) {
			t.Fatal("downmix", i)
		}
	}
}

func TestChorusWidthRamp(t *testing.T) {
	m := fxProcessor(t, FX{Chorus: Chorus{Enabled: true, Rate: 1, Depth: 100, Mix: 1}})
	x, y := make([]float32, 12000), make([]float32, 12000)
	for i := range x {
		if i >= 11500 {
			x[i] = 1
		}
	}
	if ok, _ := m.ProcessStereoGeneration(x, y, x, 0); !ok {
		t.Fatal("warmup")
	}
	e := m.Settings()
	e.FX.Chorus.Width = 100
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	for i := range x {
		x[i] = 1
	}
	if ok, _ := m.ProcessStereoGeneration(x[:fadeSamples], y[:fadeSamples], x[:fadeSamples], 0); !ok {
		t.Fatal("ramp")
	}
	for i, v := range y[:fadeSamples] {
		if math.Abs(float64(v)-float64(i+1)/fadeSamples) > 1e-6 || x[i] != 0 {
			t.Fatal(i, v, x[i])
		}
	}
	if n := testing.AllocsPerRun(50, func() { m.ProcessStereoGeneration(x[:128], y[:128], x[:128], 0) }); n != 0 {
		t.Fatal(n)
	}
}

func TestChorusWidthChannelHistory(t *testing.T) {
	// A live switch from a mono chain must give the right EQ the same
	// history, including an unfinished change of coefficients.
	m := fxProcessor(t, FX{})
	e := m.Settings()
	for _, bass := range []int{5, -4} {
		e.Master.Bass = bass
		if err := m.UpdateLiveEffects(e); err != nil {
			t.Fatal(err)
		}
		if !m.Process(make([]float32, 128), tone(128)) {
			t.Fatal("initial EQ")
		}
	}
	e.FX.Chorus = Chorus{Enabled: true, Rate: .8, Depth: 40, Mix: .3}
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	l, r := tone(2048), make([]float32, 2048)
	if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); !ok || !slices.Equal(l, r) {
		t.Fatal("unequal EQ history")
	}

	m = mixerRig(t, Mixer{Left: Lane{Pan: -100, Solo: true}}, false)
	e = m.Settings()
	e.FX.Chorus = Chorus{Enabled: true, Rate: .8, Depth: 40, Mix: 1, Width: 100}
	if err := m.UpdateLiveEffects(e); err != nil {
		t.Fatal(err)
	}
	if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); !ok || slices.Equal(l, r) || !slices.Equal(r, make([]float32, len(r))) {
		t.Fatal("crosstalk")
	}
}
