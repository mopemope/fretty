// Package nam tests offline inference only. No audio device or plugin host is needed.
package nam

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

var (
	render  = flag.String("render", "", "Core v0.6.2 render executable")
	rig     = flag.String("rig", "", "Princeton Deluxe V10 T9 B2 amp and cabinet capture")
	example = flag.String("example", "", "Core v0.6.2 example_models/wavenet.nam")
)

const (
	syntheticHash = "0ce6d9fa40ee63a53aff48a14161397cc3eb8346405ba2bbd7b468ac622af1ff"
	rigHash       = "742a534b42607c24f389c92b41c86013e6123079f22f665124ff4141fc481964"
	inputPath     = "testdata/input.wav"
	inputHash     = "e12d2a37ce4cc51f4bf1121fb8f01956c3fc13d30ae043fb990eb51c28a9736c"
	modelPath     = "testdata/synthetic.nam"
	frames        = 9233
)

func pinned(t testing.TB, path, hash string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(data)); got != hash {
		t.Fatalf("%s SHA256 = %s, want %s", path, got, hash)
	}
	return data
}

// Accept only the canonical mono float32 WAV emitted by render.
func samples(t testing.TB, data []byte) []float32 {
	t.Helper()
	const size = frames * 4
	var format struct {
		ChunkSize          uint32
		Encoding, Channels uint16
		Rate, ByteRate     uint32
		Align, Bits        uint16
	}
	le := binary.LittleEndian
	if len(data) != 44+size {
		t.Fatalf("WAV length %d, want %d", len(data), 44+size)
	}
	if _, err := binary.Decode(data[16:36], le, &format); err != nil {
		t.Fatal(err)
	}
	if string(data[:4]) != "RIFF" || le.Uint32(data[4:]) != size+36 ||
		string(data[8:16]) != "WAVEfmt " || format.ChunkSize != 16 ||
		format.Encoding != 3 || format.Channels != 1 || format.Rate != 48000 ||
		format.ByteRate != 48000*4 || format.Align != 4 || format.Bits != 32 ||
		string(data[36:40]) != "data" || le.Uint32(data[40:]) != size {
		t.Fatalf("expected %d mono float32 frames at 48000 Hz", frames)
	}
	out := make([]float32, frames)
	if _, err := binary.Decode(data[44:], le, out); err != nil {
		t.Fatal(err)
	}
	for i, x := range out {
		if !finite(float64(x)) {
			t.Fatalf("non-finite WAV sample at %d", i)
		}
	}
	return out
}

func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

type limits struct{ peak, rmse float64 }

func compare(t *testing.T, got, want []float32, limit limits) {
	t.Helper()
	if len(got) != len(want) || len(got) == 0 {
		t.Fatalf("sample counts %d and %d", len(got), len(want))
	}
	var peak, sum float64
	for i, x := range got {
		d := float64(x) - float64(want[i])
		if !finite(d) {
			t.Fatalf("non-finite difference at %d", i)
		}
		peak = max(peak, math.Abs(d))
		sum += d * d
	}
	rmse := math.Sqrt(sum / float64(len(got)))
	t.Logf("frames=%d max_abs=%.9g RMSE=%.9g", len(got), peak, rmse)
	if peak > limit.peak || rmse > limit.rmse {
		t.Errorf("exceeded max_abs=%g or RMSE=%g", limit.peak, limit.rmse)
	}
}

func checkModel(t *testing.T, data []byte, input, ref []float32, limit limits) {
	t.Helper()
	checkSizedModel(t, data, "default", input, ref, limit)
}

func checkSizedModel(t *testing.T, data []byte, size string, input, ref []float32, limit limits) {
	t.Helper()
	var baseline []float32
	for _, block := range []int{64, 1, 17, 128, 256, 512} {
		m, err := dsp.NewSizedNAM(data, size)
		if err != nil {
			t.Fatal(err)
		}
		m.SetMuted(false)
		out := make([]float32, len(input))
		for i := range out {
			out[i] = float32(math.NaN())
		}
		for i := 0; i < len(input); i += block {
			end := min(i+block, len(input))
			if !m.Process(out[i:end], input[i:end]) {
				t.Fatalf("invalid output at frame %d", i)
			}
		}
		if baseline == nil {
			t.Logf("size=%s backend=%s block=%d", size, m.NAMBackend(), block)
			compare(t, out, ref, limit)
			baseline = out
		} else {
			for i, x := range out {
				if x != baseline[i] {
					t.Errorf("size=%s block=%d frame=%d got %g, want %g at block 64", size, block, i, x, baseline[i])
					break
				}
			}
		}
		if block == 256 {
			// Measure steady-state inference after the waveform comparison.
			dst := make([]float32, block)
			ok := true
			allocs := testing.AllocsPerRun(100, func() {
				if !m.Process(dst, input[len(input)/2:len(input)/2+block]) {
					ok = false
				}
			})
			t.Logf("NAM DSP frames=%d allocs/op=%g", block, allocs)
			if !ok || allocs != 0 {
				t.Fatalf("inference ok=%t allocs/op=%g", ok, allocs)
			}
		}
	}
}

func coreOutput(t *testing.T, model []byte, options ...string) []float32 {
	t.Helper()
	// Render the verified bytes, even if the original files are replaced
	// between the Go load and either external invocation.
	dir := t.TempDir()
	snapshot := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	path := filepath.Join(dir, "output.wav")
	args := append(options, snapshot("model.nam", model), snapshot("input.wav", pinned(t, inputPath, inputHash)), path)
	if log, err := exec.CommandContext(t.Context(), *render, args...).CombinedOutput(); err != nil {
		t.Fatalf("render: %v\n%s", err, log)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return samples(t, data)
}

func oracleInput(t testing.TB) []float32 {
	t.Helper()
	return samples(t, pinned(t, inputPath, inputHash))
}

func syntheticReference(t testing.TB) []float32 {
	t.Helper()
	return samples(t, pinned(t, "testdata/core.wav", "a054bed032d71b5db2a71ab22782303d21b0eac72670256c3a3a4e8290d9bc8e"))
}

func TestOracle(t *testing.T) {
	input := oracleInput(t)
	if (*render != "") != (*example != "" || *rig != "") {
		t.Fatal("supply -render together with -example or -rig")
	}
	t.Run("Fasttanh", func(t *testing.T) {
		data := pinned(t, modelPath, syntheticHash)
		ref := syntheticReference(t)
		limit := limits{1e-5, 1e-6}
		if *render != "" {
			fresh := coreOutput(t, data)
			compare(t, fresh, ref, limit)
			ref = fresh
		}
		checkModel(t, data, input, ref, limit)
	})
	if *example != "" {
		t.Run("CoreExampleTanh", func(t *testing.T) {
			data := pinned(t, *example, "66bda2b379289eff079c0755588bc9a92760654d9cc9af1b97cf30d0e92b167d")
			checkModel(t, data, input, coreOutput(t, data), limits{1e-3, 3e-4})
		})
	}
}

func fullRig(t testing.TB) []byte {
	t.Helper()
	if *rig == "" {
		t.Skip("use make check-nam-rig with the external capture")
	}
	return pinned(t, *rig, rigHash)
}

func BenchmarkFullRig(b *testing.B) {
	data := fullRig(b)
	m, err := dsp.NewNAM(data)
	if err != nil {
		b.Fatal(err)
	}
	input := oracleInput(b)
	out := make([]float32, 256)
	m.SetMuted(false)
	b.ReportAllocs()
	i := 0
	for b.Loop() {
		if !m.Process(out, input[i:i+len(out)]) {
			b.Fatal("model fault")
		}
		i += len(out)
		if i+len(out) > len(input) {
			i = 0
		}
	}
}

func TestFullRig(t *testing.T) {
	data := fullRig(t)
	if *render == "" {
		t.Fatal("supply -render with -rig")
	}
	checkRigSizes(t, data, oracleInput(t), func(t *testing.T, options ...string) []float32 {
		return coreOutput(t, data, options...)
	})
}

func checkRigSizes(t *testing.T, data []byte, input []float32, reference func(*testing.T, ...string) []float32) {
	t.Helper()
	var previous []float32
	for _, tc := range []struct{ size, slim string }{{"smallest", "0"}, {"full", "1"}} {
		t.Run(tc.size, func(t *testing.T) {
			ref := reference(t, "--slim", tc.slim)
			if previous != nil && slices.Equal(previous, ref) {
				t.Fatal("identical references for both sizes of the pinned rig")
			}
			previous = ref
			checkSizedModel(t, data, tc.size, input, ref, limits{1e-4, 1e-5})
		})
	}
}

// Exercise the size/argument pairing on every build without running Core.
// The small network is an identity, so its output is the original DI.
// The full network has a stored independent Core render. Neither path
// generates expected samples with the implementation under test.
func TestRigSizeSelection(t *testing.T) {
	full := pinned(t, modelPath, syntheticHash)
	data := fmt.Appendf(nil, `{
		"version":"0.7.0","architecture":"SlimmableContainer","sample_rate":48000,
		"config":{"submodels":[
			{"max_value":0.5,"model":{"version":"0.5.4","architecture":"Linear","sample_rate":48000,
				"config":{"receptive_field":1,"bias":false},"weights":[1]}},
			{"max_value":1,"model":%s}
		]}
	}`, full)
	checkRigSizes(t, data, oracleInput(t), func(t *testing.T, options ...string) []float32 {
		switch {
		case slices.Equal(options, []string{"--slim", "0"}):
			return oracleInput(t)
		case slices.Equal(options, []string{"--slim", "1"}):
			return syntheticReference(t)
		default:
			t.Fatalf("unexpected render options %q", options)
			return nil
		}
	})
}

func TestRejectUnsupportedModel(t *testing.T) {
	data, err := os.ReadFile(modelPath)
	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"", `"sample_rate":null,`, `"sample_rate":44100,`} {
		if _, err := dsp.NewNAM(bytes.Replace(data, []byte(`"sample_rate": 48000,`), []byte(field), 1)); err == nil {
			t.Errorf("accepted rate field %q", field)
		}
	}
	if _, err := dsp.NewNAM(bytes.Replace(data, []byte("WaveNet"), []byte("Unsupported"), 1)); err == nil {
		t.Error("accepted unsupported architecture")
	}
}

// Checked loading must leave no probe history in the first audible sample.
func TestPreparedWaveform(t *testing.T) {
	input := oracleInput(t)
	ref := syntheticReference(t)
	r := dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: modelPath, Mix: 1}}}
	var baseline []float32
	run := func(name string, m *dsp.Mono, err error) {
		t.Helper()
		if err != nil || !m.Muted() {
			t.Fatal(name, err)
		}
		m.SetMuted(false)
		got := make([]float32, len(input))
		sizes := []int{1, 17, 64, 128, 256, 512}
		for i, j := 0, 0; i < len(input); j++ {
			end := min(len(input), i+sizes[j%len(sizes)])
			if !m.Process(got[i:end], input[i:end]) {
				t.Fatal(name, i)
			}
			i = end
		}
		if baseline == nil {
			compare(t, got, ref, limits{1e-5, 1e-6})
			baseline = got
		} else if !slices.Equal(got, baseline) {
			t.Fatal(name, "output differs from fresh model")
		}
	}
	m, err := dsp.LoadNAM(modelPath)
	run("fresh", m, err)
	m, err = dsp.LoadSessionNAM(modelPath, "", true)
	run("checked", m, err)
	m, err = m.RestartNAM()
	run("restart", m, err)
	ready, err := library.Prepare(config.Preset{Rig: &r})
	if err != nil {
		t.Fatal(err)
	}
	run("library", ready.Mono, nil)
}
