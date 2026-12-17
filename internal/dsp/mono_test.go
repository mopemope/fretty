package dsp

import (
	"math"
	"slices"
	"testing"
)

func tone(n int) []float32 {
	in := make([]float32, n)
	for i := range in {
		in[i] = float32(0.75 * math.Cos(2*math.Pi*440*float64(i)/48000))
	}
	return in
}

func TestMono(t *testing.T) {
	in := tone(2*256 + 17)
	original := slices.Clone(in)
	out := make([]float32, len(in))
	silence := make([]float32, len(in))
	var m Mono
	for _, tc := range []struct {
		name  string
		muted bool
		want  []float32
	}{
		{"startup", true, silence},
		{"bypass", false, original},
		{"mute", true, silence},
		{"resume", false, original},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name != "startup" {
				m.SetMuted(tc.muted)
			}
			for i := range out {
				out[i] = 99
			}
			for start := 0; start < len(in); start += 256 {
				end := min(start+256, len(in))
				m.Process(out[start:end], in[start:end])
			}
			if !slices.Equal(out, tc.want) {
				t.Fatal("unexpected output across blocks")
			}
			if !slices.Equal(in, original) {
				t.Fatal("input changed")
			}
		})
	}
}

func TestMonoSamples(t *testing.T) {
	var m Mono
	m.SetMuted(false)
	for _, tc := range []struct {
		name     string
		in, want []float32
	}{
		{"empty", nil, nil},
		{"single", []float32{-0.5}, []float32{-0.5}},
		{"nonfinite", []float32{2, float32(math.NaN()), -2, float32(math.Inf(1)), float32(math.Inf(-1)), 0.25}, []float32{2, 0, -2, 0, 0, 0.25}},
		{"short input", []float32{1}, []float32{1, 0, 0}},
		{"short output", []float32{1, 2, 3}, []float32{1, 2}},
		{"missing input", nil, []float32{0, 0}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := []float32{9, 9, 9, 9, 9, 9, 9}
			n := len(tc.want)
			m.Process(buf[:n], tc.in)
			if !slices.Equal(buf[:n], tc.want) || buf[n] != 9 {
				t.Fatalf("got %v, want %v and untouched guard", buf, tc.want)
			}
		})
	}
}

func TestMonoInPlace(t *testing.T) {
	var m Mono
	buf := tone(128)
	want := slices.Clone(buf)
	m.SetMuted(false)
	m.Process(buf, buf)
	if !slices.Equal(buf, want) {
		t.Fatal("in-place bypass changed samples")
	}
	m.SetMuted(true)
	m.Process(buf, buf)
	clear(want)
	if !slices.Equal(buf, want) {
		t.Fatal("in-place mute left stale samples")
	}
}

func TestMonoMuteDuringProcessing(t *testing.T) {
	var m Mono
	in := tone(256)
	out := make([]float32, len(in))
	silence := make([]float32, len(in))
	m.SetMuted(false)
	started := make(chan struct{})
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := 0; ; i++ {
			m.Process(out, in)
			if i == 0 {
				close(started)
			}
			if !slices.Equal(out, in) && !slices.Equal(out, silence) {
				t.Errorf("partial block at %d", i)
				return
			}
			select {
			case <-stop:
				// Simulate the last block after the control side requested mute.
				m.Process(out, in)
				return
			default:
			}
		}
	}()
	<-started
	for i := 0; i < 2000; i++ {
		m.SetMuted(i%2 == 0)
	}
	m.SetMuted(true)
	close(stop)
	<-done
	if !slices.Equal(out, silence) {
		t.Fatal("mute did not persist after processing stopped")
	}
}

func BenchmarkMono(b *testing.B) {
	for _, name := range []string{"bypass", "mute"} {
		b.Run(name, func(b *testing.B) {
			var m Mono
			m.SetMuted(name == "mute")
			in := tone(256)
			out := make([]float32, len(in))
			b.ReportAllocs()
			for b.Loop() {
				m.Process(out, in)
			}
		})
	}
}
