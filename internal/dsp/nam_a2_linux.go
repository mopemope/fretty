//go:build cgo && a2simd

package dsp

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"math"
	"reflect"

	"github.com/mopemope/fretty/internal/a2"
	"github.com/mopemope/fretty/internal/wavenet"
)

// NAMBuild identifies the build even when a model falls back to Go.
const NAMBuild = "A2 SIMD"

// The ordinary loader has already validated the complete file, including
// unselected submodels. Only optimize the exact WaveNet selected by NewSized.
func tryA2(data []byte, value float64) (namProcessor, string) {
	if !a2.Available() {
		return nil, ""
	}
	channels, weights, scale := a2Weights(data, value)
	if channels == 0 || len(weights) == 0 {
		return nil, ""
	}
	// Legacy .01 and matching calibrated Full captures retain the C engine.
	// For adjacent float32 scales preserve the former Go path's arithmetic,
	// including its use of the last weight rather than the config scale.
	if scale != .01 {
		cfg, last := float32(scale), weights[len(weights)-1]
		if channels != 8 || cfg <= 0 || cfg > math.MaxFloat32 || last <= 0 {
			return nil, ""
		}
		if cfg != last {
			if math.Nextafter32(cfg, last) != last {
				return nil, ""
			}
			plan := wavenet.A2FullPlan(weights)
			if plan == nil {
				return nil, ""
			}
			return plan.New(), "A2 Full (AVX2 exact)"
		}
	}
	m := a2.New(channels, weights)
	if m == nil {
		return nil, ""
	}
	variant := "Lite"
	if channels == 8 {
		variant = "Full"
	}
	return m, "A2 " + variant + " (" + m.ISA() + ")"
}

type a2Spec struct {
	Version      string         `json:"version"`
	Architecture string         `json:"architecture"`
	Rate         *float64       `json:"sample_rate"`
	Metadata     jsontext.Value `json:"metadata"`
	Config       jsontext.Value `json:"config"`
	Weights      []float32      `json:"weights"`
}

func a2Weights(data []byte, value float64) (int, []float32, float64) {
	strict := json.RejectUnknownMembers(true)
	var spec a2Spec
	if json.Unmarshal(data, &spec, strict) != nil || spec.Version != "0.7.0" {
		return 0, nil, 0
	}
	if spec.Architecture == "SlimmableContainer" {
		var container struct {
			Submodels []struct {
				Max   float64        `json:"max_value"`
				Model jsontext.Value `json:"model"`
			} `json:"submodels"`
		}
		if len(spec.Weights) != 0 || json.Unmarshal(spec.Config, &container, strict) != nil || len(container.Submodels) == 0 {
			return 0, nil, 0
		}
		for i, sub := range container.Submodels {
			if value < sub.Max || i == len(container.Submodels)-1 {
				spec = a2Spec{}
				if json.Unmarshal(sub.Model, &spec, strict) != nil {
					return 0, nil, 0
				}
				break
			}
		}
	}
	if spec.Architecture != "WaveNet" || spec.Version != "0.7.0" || (spec.Rate != nil && *spec.Rate != 48000) {
		return 0, nil, 0
	}

	var cfg struct {
		Layers []map[string]any `json:"layers"`
		Head   any              `json:"head"`
		Scale  float64          `json:"head_scale"`
	}
	if json.Unmarshal(spec.Config, &cfg, strict) != nil || len(cfg.Layers) != 1 || cfg.Head != nil {
		return 0, nil, 0
	}
	layer := cfg.Layers[0]
	width, ok := layer["channels"].(float64)
	if !ok || (width != 3 && width != 8) || !matchesA2(layer, width) {
		return 0, nil, 0
	}
	return int(width), spec.Weights, cfg.Scale
}

// A closed set of fields prevents new operators with unchanged weight counts
// from silently taking the fixed C kernel. JSON numbers decode as float64.
func matchesA2(layer map[string]any, width float64) bool {
	kernels, dilations := wavenet.A2Layout()
	numbers := func(values []int) []any {
		out := make([]any, len(values))
		for i, v := range values {
			out[i] = float64(v)
		}
		return out
	}
	activation := map[string]any{"type": "LeakyReLU", "negative_slope": .01}
	required := map[string]any{
		"input_size": 1.0, "condition_size": 1.0, "channels": width,
		"head":         map[string]any{"out_channels": 1.0, "kernel_size": 16.0, "bias": true},
		"kernel_sizes": numbers(kernels), "dilations": numbers(dilations),
		"activation": activation, "gating_mode": "none",
	}
	optional := map[string]any{
		"secondary_activation": nil, "slimmable": nil, "bottleneck": width,
		"groups_input": 1.0, "groups_input_mixin": 1.0,
		"layer1x1": map[string]any{"active": true, "groups": 1.0},
		"head1x1":  map[string]any{"active": false, "groups": 1.0, "out_channels": 1.0},
	}
	for _, name := range []string{"conv_pre_film", "conv_post_film", "input_mixin_pre_film", "input_mixin_post_film", "activation_pre_film", "activation_post_film", "layer1x1_post_film", "head1x1_post_film"} {
		optional[name] = map[string]any{"active": false, "shift": true, "groups": 1.0}
	}
	for key := range required {
		if _, ok := layer[key]; !ok {
			return false
		}
	}
	for key, got := range layer {
		want, ok := required[key]
		if !ok {
			want, ok = optional[key]
			if !ok {
				return false
			}
		}
		if key == "activation" || key == "gating_mode" || key == "secondary_activation" {
			if values, ok := got.([]any); ok {
				if len(values) != 23 {
					return false
				}
				for _, v := range values {
					if !reflect.DeepEqual(v, want) {
						return false
					}
				}
				continue
			}
		}
		if !reflect.DeepEqual(got, want) {
			return false
		}
	}
	return true
}
