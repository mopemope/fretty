package dsp

import (
	"os"
	"testing"
)

func BenchmarkNAM(b *testing.B) {
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		b.Fatal(err)
	}
	m, err := NewNAM(data)
	if err != nil {
		b.Fatal(err)
	}
	in := tone(256)
	out := make([]float32, len(in))
	m.SetMuted(false)
	b.ReportAllocs()
	for b.Loop() {
		if !m.Process(out, in) {
			b.Fatal("model fault")
		}
	}
}

func TestNAMGainOrder(t *testing.T) {
	data, err := os.ReadFile("../nam/testdata/synthetic.nam")
	if err != nil {
		t.Fatal(err)
	}
	load := func() *Mono {
		m, err := NewNAM(data)
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		return m
	}
	m, ref := load(), load()
	m.SetGains(-20, 6)
	in := tone(257)
	got, want := make([]float32, len(in)), make([]float32, len(in))
	if !m.Process(got, in) {
		t.Fatal("gain fault")
	}
	for i := range in {
		in[i] *= .1
	}
	if !ref.Process(want, in) {
		t.Fatal("reference fault")
	}
	for i, x := range got {
		if x != want[i]*float32(1.9952623149688795) {
			t.Fatalf("gain order at %d: %g vs %g before output gain", i, x, want[i])
		}
	}
}
