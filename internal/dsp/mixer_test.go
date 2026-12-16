package dsp

import (
	"math"
	"testing"
)

func mixerRig(t *testing.T, mix Mixer, post bool) *Mono {
	t.Helper()
	rig := Rig{Mixer: &mix}
	for _, branch := range []string{"left", "right", "post"} {
		if !post && branch == "post" {
			break
		}
		rig.Blocks = append(rig.Blocks, Block{ID: branch, Branch: branch, Kind: "nam", File: "../nam/testdata/synthetic.nam", Mix: 1, Bypass: branch != "post"})
	}
	m, err := rig.Prepare()
	if err != nil {
		t.Fatal(err)
	}
	m.SetMuted(false)
	return m
}

func TestMixer(t *testing.T) {
	for _, tc := range []struct {
		name string
		mix  Mixer
		l, r float32
	}{
		{"solo", Mixer{Balance: 50, Left: Lane{Pan: -50, Solo: true, Invert: true}}, -.375, -.25},
		{"right", Mixer{Balance: -50, Right: Lane{Solo: true}}, .5, .25},
		{"both", Mixer{Left: Lane{Pan: -100, Solo: true}, Right: Lane{Pan: 100, Solo: true, Invert: true}}, 1, -1},
		{"cancel", Mixer{Right: Lane{Invert: true}}, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := mixerRig(t, tc.mix, false)
			l, r := []float32{1}, []float32{0}
			if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); !ok || l[0] != tc.l || r[0] != tc.r {
				t.Fatal(l, r)
			}
			if !m.Process(l, []float32{1}) || l[0] != (tc.l+tc.r)/2 {
				t.Fatal(l)
			}
		})
	}
}

func TestMixerBeforePost(t *testing.T) {
	m := mixerRig(t, Mixer{Left: Lane{Pan: 100, Solo: true, Invert: true}}, true)
	spy := &mergeSpy{}
	m.chain.stages[2].model = spy
	l, r := []float32{1}, []float32{0}
	if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); !ok || spy.input[0] != -.5 || l[0] != .25 || r[0] != .25 {
		t.Fatal(spy, l, r)
	}
}

func TestMixerDelay(t *testing.T) {
	mix := Mixer{Left: Lane{Pan: -100, DelaySamples: 513}, Right: Lane{Pan: 100, DelaySamples: 4800}}
	for _, n := range []int{10000, 1, 73, 512} {
		m := mixerRig(t, mix, false)
		l, r := make([]float32, 10000), make([]float32, 10000)
		l[0], l[4900] = 1, -1
		for i := 0; i < len(l); i += n {
			end := min(len(l), i+n)
			if ok, _ := m.ProcessStereoGeneration(l[i:end], r[i:end], l[i:end], 0); !ok {
				t.Fatal(n, i)
			}
		}
		for i := range l {
			var a, b float32
			if i == 513 {
				a = 1
			} else if i == 5413 {
				a = -1
			}
			if i == 4800 {
				b = 1
			} else if i == 9700 {
				b = -1
			}
			if l[i] != a || r[i] != b {
				t.Fatal(n, i, l[i], r[i])
			}
		}
	}
	m := mixerRig(t, mix, false)
	x := make([]float32, 5000)
	m.Process(x[:1], []float32{1})
	m.SetMuted(true)
	m.Process(x[:1], nil)
	m.SetMuted(false)
	if !m.Process(x, nil) {
		t.Fatal("fault")
	}
	for i, v := range x {
		if v != 0 {
			t.Fatal(i, v)
		}
	}
	if a := testing.AllocsPerRun(100, func() {
		if !m.Process(x[:128], nil) {
			t.Fatal("process")
		}
	}); a != 0 {
		t.Fatal(a)
	}
}

func TestMixerOverflow(t *testing.T) {
	m := mixerRig(t, Mixer{Left: Lane{Pan: 100}, Right: Lane{Pan: 100}}, false)
	l, r := []float32{1, math.MaxFloat32}, []float32{1, 1}
	if ok, _ := m.ProcessStereoGeneration(l, r, l, 0); ok || l[0] != 0 || r[0] != 0 || l[1] != 0 || r[1] != 0 {
		t.Fatal(l, r)
	}
	if m.Process(l, nil) {
		t.Fatal("fault not latched")
	}
}
