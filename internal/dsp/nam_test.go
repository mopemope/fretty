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
