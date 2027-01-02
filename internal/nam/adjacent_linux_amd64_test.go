//go:build cgo && a2simd

package nam

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math"
	"testing"

	gonam "github.com/meteuix/vst3go/v2/pkg/dsp/nam"
	"github.com/mopemope/fretty/internal/a2"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/wavenet"
)

func TestA2FullAdjacentScale(t *testing.T) {
	checkA2Scale(t, 1)
}

func TestA2LiteScale(t *testing.T) {
	checkA2Scale(t, 0)
}

func checkA2Scale(t *testing.T, index int) {
	t.Helper()
	const scale float32 = .0125
	selected, w := shapes[index].data(t)
	legacy, legacyWeights := shapes[1-index].data(t)
	wantOther := legacyBackend(t, shapes[1-index], legacyWeights)
	var models [2]any
	models[1-index] = jsontext.Value(legacy)
	sizes := []string{"default", "full"}
	other := "smallest"
	directions := []float32{0, 1}
	if index == 0 {
		sizes = []string{"smallest"}
		other = "default"
		directions = append(directions, scale)
	}
	var doc map[string]any
	if err := json.Unmarshal(selected, &doc); err != nil {
		t.Fatal(err)
	}
	cfg := doc["config"].(map[string]any)
	weights := doc["weights"].([]any)
	weights[len(weights)-1] = scale
	want := "Go"
	if a2.Available() && wavenet.A2Plan(shapes[index].channels, w) != nil {
		want = "A2 " + shapes[index].name + " (AVX2 exact)"
	}
	t.Log("calibrated backend", want)
	models[index] = doc
	marshal := func(v any) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, dir := range directions {
		next := math.Nextafter32(scale, dir)
		cfg["head_scale"] = next
		data := marshal(map[string]any{"version": "0.7.0", "architecture": "SlimmableContainer", "sample_rate": 48000, "weights": []float32{},
			"config": map[string]any{"submodels": []any{
				map[string]any{"max_value": .5, "model": models[0]},
				map[string]any{"max_value": 1, "model": models[1]},
			}}})
		f, err := gonam.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := f.NewSized(float64(index))
		if err != nil {
			t.Fatal(err)
		}
		input := oracleInput(t)
		out := make([]float32, len(input))
		ref.Process(input, out)
		unselected, err := dsp.NewSizedNAM(data, other)
		if err != nil {
			t.Fatal(err)
		}
		if got := unselected.NAMBackend(); got != wantOther {
			t.Fatalf("size=%s got %s want %s", other, got, wantOther)
		}
		for _, size := range sizes {
			m, err := dsp.NewSizedNAM(data, size)
			if err != nil {
				t.Fatal(err)
			}
			if m.NAMBackend() != want {
				t.Fatalf("size=%s scale=%g got %s want %s", size, next, m.NAMBackend(), want)
			}
			m.SetMuted(false)
			got := append([]float32(nil), input...)
			blocks := []int{1, 17, 64, 127, 128, 129, 257, 512}
			for i, j := 0, 0; i < len(got); j++ {
				end := min(len(got), i+blocks[j%len(blocks)])
				if !m.Process(got[i:end], got[i:end]) {
					t.Fatal("inference failed")
				}
				i = end
			}
			for i, x := range got {
				if math.Float32bits(x) != math.Float32bits(out[i]) {
					t.Fatalf("sample %d: got %g want %g", i, x, out[i])
				}
			}
		}
		if next == scale {
			continue
		}
		// A second ULP takes this outside the recognized export.
		cfg["head_scale"] = math.Nextafter32(next, dir)
		m, err := dsp.NewNAM(marshal(doc))
		if err != nil {
			t.Fatal(err)
		}
		if m.NAMBackend() != "Go" {
			t.Fatal("accelerated a two-ULP mismatch")
		}
	}
}
