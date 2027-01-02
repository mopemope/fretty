//go:build cgo && a2simd

package nam

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	gonam "github.com/meteuix/vst3go/v2/pkg/dsp/nam"
	"github.com/mopemope/fretty/internal/a2"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/wavenet"
	"golang.org/x/sys/cpu"
)

func exactBackend(name string) string {
	if cpu.X86.HasAVX512 && cpu.X86.HasAVX512F {
		return "A2 " + name + " (AVX-512 exact)"
	}
	return "A2 " + name + " (AVX2 exact)"
}

func legacyBackend(t *testing.T, s a2Shape, w []float32) string {
	t.Helper()
	if !a2.Available() {
		return "Go"
	}
	m := a2.New(s.channels, w)
	if m == nil {
		t.Fatal("A2 initialization failed")
	}
	defer m.Close()
	return "A2 " + s.name + " (" + m.ISA() + ")"
}

func TestA2Dispatch(t *testing.T) {
	path := filepath.Join(t.TempDir(), "unrelated.nam")
	check := func(data []byte, size, prefix string) {
		t.Helper()
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		info, err := dsp.CheckSizedNAM(path, size)
		if err != nil || !strings.HasPrefix(info.Backend, prefix) {
			t.Fatalf("%s: got %q, want %q: %v", size, info.Backend, prefix, err)
		}
	}
	if os.Getenv("A2_EXPECT_SCALAR") == "1" && a2.Available() {
		t.Fatal("expected forced scalar build")
	}
	marshal := func(v any) []byte {
		t.Helper()
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	for _, s := range shapes {
		t.Log("head_scale", s.name)
		data, w := s.data(t)
		var doc map[string]any
		if err := json.Unmarshal(data, &doc); err != nil {
			t.Fatal(err)
		}
		cfg := doc["config"].(map[string]any)
		weights := doc["weights"].([]any)
		// Exported config and final weight can differ below float32 precision.
		cfg["head_scale"] = .0125000001
		weights[len(weights)-1] = .0125
		data = marshal(doc)
		if !a2.Available() || (s.channels == 3 && wavenet.A2Plan(s.channels, w) == nil) {
			check(data, "default", "Go")
			continue
		}
		legacy := legacyBackend(t, s, w)
		want := legacy
		if s.channels == 3 {
			want = exactBackend(s.name)
		}
		check(data, "default", want)
		f, err := gonam.Parse(data)
		if err != nil {
			t.Fatal(err)
		}
		m, err := f.New()
		if err != nil {
			t.Fatal(err)
		}
		input := oracleInput(t)
		goOutput := make([]float32, len(input))
		m.Process(input, goOutput)
		checkModel(t, data, input, goOutput, limits{1e-5, 1e-6})

		cfg["head_scale"] = .02
		check(marshal(doc), "default", "Go")
		delete(cfg, "head_scale")
		check(marshal(doc), "default", "Go")
		cfg["head_scale"] = .01
		check(marshal(doc), "default", legacy)
	}
	if !a2.Available() {
		for _, s := range shapes {
			data, _ := s.data(t)
			check(data, "default", "Go")
		}
		return
	}
	input := oracleInput(t)
	for _, s := range shapes {
		data, _ := s.data(t)
		check(data, "default", "A2 "+s.name+" (")
		ref := make([]float32, len(input))
		s.engine(t, true)(input, ref)
		checkModel(t, data, input, ref, limits{1e-5, 1e-6})
		rig := dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}
		m, err := rig.Prepare()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(m.NAMBackend(), "A2 "+s.name+" (") {
			t.Fatal(m.NAMBackend())
		}
		mixed := dsp.Rig{Blocks: []dsp.Block{rig.Blocks[0], {ID: "other", Kind: "nam", File: "testdata/synthetic.nam", Mix: 1}}}
		both, err := mixed.Prepare()
		if err != nil || both.NAMBackend() != "Mixed" {
			t.Fatal("mixed backend", err)
		}
		runtime.GC() // The temporary Mono used to construct this stage is gone.
		m.SetMuted(false)
		out := make([]float32, len(input))
		if !m.Process(out, input) {
			t.Fatal("rig failed")
		}
		compare(t, out, ref, limits{1e-5, 1e-6})
		m.SetMuted(true)
		if !m.Process(out[:65], input[:65]) {
			t.Fatal("muted rig failed")
		}
		for _, x := range out[:65] {
			if x != 0 {
				t.Fatal("muted rig audible")
			}
		}
		m.SetMuted(false)
		if allocs := testing.AllocsPerRun(20, func() {
			if !m.Process(out[:128], input[:128]) {
				t.Fatal("rig failed")
			}
		}); allocs != 0 {
			t.Fatalf("rig allocs/op=%g", allocs)
		}
		doubled, err := rig.Prepare2x()
		if err != nil {
			t.Fatal(err)
		}
		runtime.GC()
		doubled.SetMuted(false)
		if allocs := testing.AllocsPerRun(20, func() {
			if !doubled.Process(out[:128], input[:128]) {
				t.Fatal("2x rig failed")
			}
		}); allocs != 0 || doubled.OversampleDelay() != 48 {
			t.Fatalf("2x rig allocs/op=%g delay=%d", allocs, doubled.OversampleDelay())
		}
	}

	lite, _ := shapes[0].data(t)
	full, _ := shapes[1].data(t)
	var doc map[string]any
	if err := json.Unmarshal(lite, &doc); err != nil {
		t.Fatal(err)
	}
	layer := doc["config"].(map[string]any)["layers"].([]any)[0].(map[string]any)
	for _, key := range []string{"activation", "gating_mode", "secondary_activation"} {
		values := make([]any, 23)
		for i := range values {
			values[i] = layer[key]
		}
		layer[key] = values
	}
	layer["layer1x1"] = map[string]any{"active": true, "groups": 1}
	layer["conv_pre_film"] = map[string]any{"active": false, "shift": true, "groups": 1}
	container := func() []byte {
		return marshal(map[string]any{"version": "0.7.0", "architecture": "SlimmableContainer", "sample_rate": 48000, "weights": []float32{},
			"config": map[string]any{"submodels": []any{
				map[string]any{"max_value": .5, "model": doc},
				map[string]any{"max_value": 1, "model": jsontext.Value(full)},
			}}})
	}
	check(container(), "smallest", "A2 Lite (")
	check(container(), "full", "A2 Full (")
	check(container(), "default", "A2 Full (")
	layer["future_operator"] = true
	check(marshal(doc), "default", "Go")
	delete(layer, "future_operator")
	layer["dilations"].([]any)[0] = 2
	check(container(), "smallest", "Go")
	check(container(), "default", "A2 Full (")
	layer["dilations"].([]any)[0] = 1
	layer["activation"].([]any)[22] = map[string]any{"type": "LeakyReLU", "negative_slope": .02}
	check(marshal(doc), "default", "Go")
	layer["activation"].([]any)[22] = layer["activation"].([]any)[0]
	doc["weights"] = doc["weights"].([]any)[1:]
	if _, err := dsp.NewNAM(marshal(doc)); err == nil {
		t.Fatal("invalid weight count accepted")
	}
}
