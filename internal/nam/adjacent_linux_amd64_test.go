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
	lite, _ := shapes[0].data(t)
	full, w := shapes[1].data(t)
	var doc map[string]any
	if err := json.Unmarshal(full, &doc); err != nil {
		t.Fatal(err)
	}
	cfg := doc["config"].(map[string]any)
	weights := doc["weights"].([]any)
	const scale float32 = .0125
	weights[len(weights)-1] = scale
	want := "Go"
	if a2.Available() && wavenet.A2FullPlan(w) != nil {
		want = "A2 Full (AVX2 exact)"
	}
	t.Log("adjacent backend", want)
	marshal := func(v any) []byte {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, dir := range []float32{0, 1} {
		next := math.Nextafter32(scale, dir)
		cfg["head_scale"] = next
		data := marshal(map[string]any{"version": "0.7.0", "architecture": "SlimmableContainer", "sample_rate": 48000, "weights": []float32{},
			"config": map[string]any{"submodels": []any{
				map[string]any{"max_value": .5, "model": jsontext.Value(lite)},
				map[string]any{"max_value": 1, "model": doc},
			}}})
		f, err := gonam.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := f.NewSized(1)
		if err != nil {
			t.Fatal(err)
		}
		input := oracleInput(t)
		out := make([]float32, len(input))
		ref.Process(input, out)
		small, err := dsp.NewSizedNAM(data, "smallest")
		if err != nil {
			t.Fatal(err)
		}
		if small.NAMBackend() == "A2 Full (AVX2 exact)" {
			t.Fatal("selected Full for smallest")
		}
		for _, size := range []string{"default", "full"} {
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
