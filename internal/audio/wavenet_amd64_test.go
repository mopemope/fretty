//go:build !purego

package audio

import (
	"bytes"
	"math"
	"testing"

	"github.com/mopemope/fretty.go/internal/dsp"
	"golang.org/x/sys/cpu"
)

func TestWaveNetDispatch(t *testing.T) {
	backend := "Go"
	if cpu.X86.HasAVX2 {
		backend = "WaveNet AVX2"
	}
	t.Log("expected backend", backend)
	for _, width := range []int{8, 16} {
		data := waveData(t, width)
		m, err := dsp.NewNAM(data)
		if err != nil {
			t.Fatal(err)
		}
		if got := m.NAMBackend(); got != backend {
			t.Fatalf("width=%d backend=%q want=%q", width, got, backend)
		}
		m.SetMuted(false)
		src := make([]float32, 4099)
		for i := range src {
			src[i] = float32(.25 * math.Sin(.0001*float64(i*i)))
		}
		want := make([]float32, len(src))
		waveModel(t, data).Process(src, want)
		for i := 0; i < len(src); i += 129 {
			end := min(i+129, len(src))
			if !m.Process(src[i:end], src[i:end]) {
				t.Fatalf("width=%d failed processing at %d", width, i)
			}
		}
		for i, x := range src {
			if math.Float32bits(x) != math.Float32bits(want[i]) {
				t.Fatalf("width=%d sample=%d got=%g want=%g", width, i, x, want[i])
			}
		}
	}
}

func TestWaveNetFallback(t *testing.T) {
	data := waveData(t, 8)
	for name, other := range map[string][]byte{
		"width":      waveData(t, 6),
		"activation": bytes.Replace(data, []byte("Fasttanh"), []byte("ReLU"), 1),
		"extension":  bytes.Replace(data, []byte(`"gated":false`), []byte(`"gated":false,"groups_input":1`), 1),
		"alias":      bytes.Replace(data, []byte(`"config"`), []byte(`"Config"`), 1),
	} {
		m, err := dsp.NewNAM(other)
		if err != nil {
			t.Errorf("%s: %v", name, err)
		} else if got := m.NAMBackend(); got != "Go" {
			t.Errorf("%s backend=%q want Go", name, got)
		}
	}
	if _, err := dsp.NewSizedNAM(data, "smallest"); err == nil {
		t.Fatal("accepted smallest for fixed-width WaveNet")
	}
	if _, err := dsp.NewNAM(bytes.Replace(data, []byte(`"weights":[`), []byte(`"weights":[0,`), 1)); err == nil {
		t.Fatal("accepted extra weight")
	}
}
