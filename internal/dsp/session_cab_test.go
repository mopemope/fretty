package dsp

import (
	"os"
	"slices"
	"testing"
)

func TestSessionCab(t *testing.T) {
	const path = "../nam/testdata/synthetic.nam"
	m, err := LoadSessionNAM(path, "", true)
	if err != nil {
		t.Fatal(err)
	}
	v := m.Settings()
	v.Master.Middle = 3
	if err = m.UpdateEffects(v); err != nil {
		t.Fatal(err)
	}
	cab := cabWave(t, "Cab", "cab", []float32{.5, -.25})
	_, hash, err := cab.ReadAsset()
	if err != nil {
		t.Fatal(err)
	}
	next, err := m.WithCabIR(cab.File, hash)
	if err != nil {
		t.Fatal(err)
	}
	ref, err := (Rig{Master: v.Master, Blocks: []Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}, cab}}).Prepare()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(cab.File); err != nil {
		t.Fatal(err)
	}
	restored, err := next.RestartNAM()
	if err != nil {
		t.Fatal(err)
	}
	without, err := next.WithCabIR("", "")
	if err != nil {
		t.Fatal(err)
	}
	if next.SessionCabFile() != cab.File || restored.SessionCabFile() != cab.File || without.SessionCabFile() != "" || without.Settings() != v {
		t.Fatal("Cab state")
	}
	render := func(m *Mono) []float32 {
		if !m.Muted() {
			t.Fatal("not muted")
		}
		m.SetMuted(false)
		x := make([]float32, 1024)
		x[0] = .5
		if !m.Process(x, x) {
			t.Fatal("process")
		}
		return x
	}
	got := render(next)
	plain := render(m)
	if slices.Equal(got, plain) || !slices.Equal(got, render(ref)) || !slices.Equal(got, render(restored)) || !slices.Equal(plain, render(without)) {
		t.Fatal("Cab response or rollback")
	}
}

func TestSessionCabSettings(t *testing.T) {
	m, err := LoadSessionNAM("../nam/testdata/synthetic.nam", "", true)
	if err != nil {
		t.Fatal(err)
	}
	cab := cabWave(t, "Cab", "cab", []float32{.5, -.25})
	m, err = m.WithCabIR(cab.File, "")
	if err != nil {
		t.Fatal(err)
	}
	edit := m.Settings()
	edit.Blocks[1].Bypass = true
	edit.Blocks[1].InDB, edit.Blocks[1].OutDB, edit.Blocks[1].Mix = 2, -3, 0
	if err := m.UpdateEffects(edit); err != nil {
		t.Fatal(err)
	}
	next, err := m.RestartNAM()
	if err != nil || next.Settings() != edit {
		t.Fatal("lost settings on rollback", err)
	}
	other := cabWave(t, "Other", "cab", []float32{.25})
	next, err = m.WithCabIR(other.File, "")
	if err != nil || next.Settings() != edit {
		t.Fatal("lost settings on replacement", err)
	}
}
