package dsp

import (
	"math"
	"slices"
	"testing"
)

func TestSessionNAMKnobs(t *testing.T) {
	const path = "../nam/testdata/synthetic.nam"
	m, err := LoadSessionNAM(path, "", false)
	if err != nil {
		t.Fatal(err)
	}
	rig, err := (Rig{Blocks: []Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if m.Settings() != rig.Settings() {
		t.Fatal("standalone defaults differ from a neutral NAM stage")
	}
	v := m.Settings()
	v.Gate.Enabled = true
	v.Gate.Threshold = -28
	v.Master.Bass, v.Master.Middle, v.Master.Treble = 6, -4, 3
	if err = m.UpdateEffects(v); err != nil {
		t.Fatal(err)
	}
	if err = rig.UpdateEffects(v); err != nil {
		t.Fatal(err)
	}
	restarted, err := m.RestartNAM()
	if err != nil {
		t.Fatal(err)
	}
	if restarted.Settings() != v || !restarted.Muted() || restarted.SessionNAMHash() != m.SessionNAMHash() {
		t.Fatal("lost session on rollback")
	}
	flat, err := LoadNAM(path)
	if err != nil {
		t.Fatal(err)
	}
	in := make([]float32, 2048)
	for i := range in {
		in[i] = .25 * float32(math.Sin(2*math.Pi*150*float64(i)/48000))
	}
	render := func(m *Mono, step int) []float32 {
		m.SetMuted(false)
		out := make([]float32, len(in))
		for start := 0; start < len(in); start += step {
			end := min(start+step, len(in))
			if !m.Process(out[start:end], in[start:end]) {
				t.Fatal("processing failed")
			}
		}
		return out
	}
	got := render(m, 128)
	if slices.Equal(got, render(flat, 128)) || !slices.Equal(got, render(rig, 128)) || !slices.Equal(got, render(restarted, 17)) {
		t.Fatal("unexpected Gate/EQ response or split-dependent output")
	}
	if n := testing.AllocsPerRun(25, func() { m.Process(got[:128], in[:128]) }); n != 0 {
		t.Fatalf("allocs %v", n)
	}
}
