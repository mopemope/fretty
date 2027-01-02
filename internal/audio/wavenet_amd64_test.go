//go:build !purego

package audio

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
	"golang.org/x/sys/cpu"
)

func expectedWaveNetBackend() string {
	if cpu.X86.HasAVX2 {
		return "WaveNet AVX2"
	}
	return "Go"
}

func explicitResidual(t testing.TB, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	other := bytes.Replace(data, []byte(`"gated":false`), []byte(`"gated":false,"layer1x1":{"active":true,"groups":1}`), 1)
	if bytes.Equal(data, other) {
		t.Fatal("missing WaveNet layer")
	}
	out := filepath.Join(t.TempDir(), "residual.nam")
	if err := os.WriteFile(out, other, 0600); err != nil {
		t.Fatal(err)
	}
	return out
}

func BenchmarkWaveNetResidual(b *testing.B) {
	for _, width := range []int{8, 16} {
		spec := overlapCase{width: width, taps: 256}.rig(b)
		spec.Blocks[0].File = explicitResidual(b, spec.Blocks[0].File)
		backend := prepared(b, spec).NAMBackend()
		b.Run(fmt.Sprintf("Wave%d/%s", width, backend), func(b *testing.B) {
			benchmarkOverlap(b, spec, 128, false)
		})
	}
}

// The old and next Rig can share a parsed model. Their two phases and
// their convolution histories must stay independent throughout an overlap.
func TestWaveNet2xOverlap(t *testing.T) {
	t.Run("Wave8", func(t *testing.T) { checkWaveNet2xOverlap(t, 8) })
	t.Run("Wave16", func(t *testing.T) { checkWaveNet2xOverlap(t, 16) })
}

func checkWaveNet2xOverlap(t *testing.T, width int) {
	path := explicitResidual(t, budgetWaveNet(t, width))
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	// The equivalent gating_mode spelling selects the pinned Go processor
	// with the same weights and residual layer.
	ref := filepath.Join(t.TempDir(), "reference.nam")
	data = bytes.Replace(data, []byte(`"gated":false`), []byte(`"gating_mode":"none"`), 1)
	if err := os.WriteFile(ref, data, 0600); err != nil {
		t.Fatal(err)
	}
	var builder dsp.RigBuilder
	prepare := func(file, backend string) *dsp.Mono {
		t.Helper()
		m, err := builder.Prepare2x(dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: file, Mix: 1}}})
		if err != nil {
			t.Fatal(err)
		}
		if m.NAMBackend() != backend || m.OversampleDelay() != 48 {
			t.Fatalf("backend=%s delay=%d", m.NAMBackend(), m.OversampleDelay())
		}
		m.SetMuted(false)
		return m
	}
	backend := expectedWaveNetBackend()
	const frames = 4099
	var in, want [2][frames]float32
	pair := [2]*dsp.Mono{prepare(path, backend), prepare(path, backend)}
	for r := range pair {
		for i := range in[r][:frames-512] {
			in[r][i] = float32(.4 * math.Sin(.0001*float64((r+1)*i*i)))
		}
		if !prepare(ref, "Go").Process(want[r][:], in[r][:]) {
			t.Fatal("reference failed")
		}
	}
	if want[0] == want[1] {
		t.Fatal("reference streams must differ")
	}
	sizes := [...]int{128, 15, 16, 17, 1, 255, 256, 257, 512}
	for start, j := 0, 0; start < frames; j++ {
		end := min(start+sizes[j%len(sizes)], frames)
		for r, m := range pair {
			x := in[r][start:end:end]
			if !m.Process(x, x) {
				t.Fatalf("rig %d failed at %d", r, start)
			}
			for i, v := range x {
				if math.Float32bits(v) != math.Float32bits(want[r][start+i]) {
					t.Fatalf("rig %d frame %d got %g want %g", r, start+i, v, want[r][start+i])
				}
			}
		}
		start = end
	}
}

func TestWaveNetDispatch(t *testing.T) {
	backend := expectedWaveNetBackend()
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
	explicit := bytes.Replace(data, []byte(`"gated":false`), []byte(`"gated":false,"groups_input":1,"groups_input_mixin":1`), 1)
	if m, err := dsp.NewNAM(explicit); err != nil || m.NAMBackend() != expectedWaveNetBackend() {
		t.Fatalf("explicit dense dispatch: %v %v", m, err)
	}
	for name, other := range map[string][]byte{
		"width":      waveData(t, 6),
		"activation": bytes.Replace(data, []byte("Fasttanh"), []byte("ReLU"), 1),
		"extension":  bytes.Replace(data, []byte(`"gated":false`), []byte(`"gating_mode":"none"`), 1),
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
