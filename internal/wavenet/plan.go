// Package wavenet accelerates dense WaveNet layouts. The pinned
// NAM loader remains responsible for file validation and all other layouts.
package wavenet

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
)

type stackConfig struct {
	GroupsInput jsontext.Value `json:"groups_input,omitzero"`
	GroupsMixin jsontext.Value `json:"groups_input_mixin,omitzero"`
	Layer1x1    jsontext.Value `json:"layer1x1,omitzero"`
	Input       int            `json:"input_size"`
	Condition   int            `json:"condition_size"`
	Head        int            `json:"head_size"`
	Channels    int            `json:"channels"`
	Kernel      int            `json:"kernel_size"`
	Dilations   []int          `json:"dilations"`
	Activation  string         `json:"activation"`
	Gated       bool           `json:"gated"`
	HeadBias    bool           `json:"head_bias"`
}

// Match only the omitted default and an explicit integer 1. In particular,
// null and aliases must never widen the fast path.
func dense(groups jsontext.Value) bool { return groups == nil || string(groups) == "1" }

// The pinned loader defaults to an active, ungrouped 1x1 residual.
// Only that exact operation is implemented by the packed kernel.
func denseResidual(raw jsontext.Value) bool {
	if raw == nil {
		return true
	}
	var layer struct {
		Active bool           `json:"active"`
		Groups jsontext.Value `json:"groups"`
	}
	return json.Unmarshal(raw, &layer, json.RejectUnknownMembers(true)) == nil &&
		layer.Active && string(layer.Groups) == "1"
}

// Plan is immutable and can be shared between probe and playback builds.
type Plan struct {
	stacks []packedStack
	scale  float32
	warm   int
}

// Parse selects a backend only after nam.Parse has validated the entire
// file. Reject extra fields, including case aliases and optional extensions,
// so no additional processing can silently disappear.
func Parse(data []byte) *Plan {
	if mac2 == nil {
		return nil
	}
	var file struct {
		Version      string         `json:"version"`
		Architecture string         `json:"architecture"`
		Rate         float64        `json:"sample_rate"`
		Metadata     jsontext.Value `json:"metadata"`
		Config       struct {
			Layers []stackConfig `json:"layers"`
			Head   *struct{}     `json:"head"`
			Scale  float64       `json:"head_scale"`
		} `json:"config"`
		Weights []float32 `json:"weights"`
	}
	if json.Unmarshal(data, &file, json.RejectUnknownMembers(true)) != nil ||
		file.Architecture != "WaveNet" || file.Rate != 48000 || file.Config.Head != nil {
		return nil
	}
	stacks := file.Config.Layers
	if len(stacks) == 0 || len(stacks) > 8 {
		return nil
	}
	// Bound the fast path's geometry before sizing histories or packing
	// weights. Each layer uses a dilated conv, mono mixin and 1x1 residual.
	input, count, warm := 1, 1, 1 // final weight is the scale
	for i, s := range stacks {
		c := s.Channels
		if !dense(s.GroupsInput) || !dense(s.GroupsMixin) || !denseResidual(s.Layer1x1) {
			return nil
		}
		if c < 4 || c > 64 || c%4 != 0 || s.Input != input ||
			s.Condition != 1 || s.Gated || (s.Activation != "Tanh" && s.Activation != "Fasttanh") ||
			len(s.Dilations) == 0 || len(s.Dilations) > 32 {
			return nil
		}
		if s.Kernel != 3 && s.Kernel != 6 && s.Kernel != 15 {
			return nil
		}
		if (i > 0 && stacks[i-1].Head != c) || s.Head < 1 || s.Head > 64 {
			return nil
		}
		for _, d := range s.Dilations {
			if d < 1 || d > 16384 {
				return nil
			}
			warm += (s.Kernel - 1) * d
		}
		count += input*c + len(s.Dilations)*((s.Kernel+1)*c*c+3*c) + c*s.Head
		if s.HeadBias {
			count += s.Head
		}
		input = c
	}
	if stacks[len(stacks)-1].Head != 1 || len(file.Weights) != count || warm > 65536 {
		return nil
	}
	return packPlan(stacks, file.Weights, warm)
}
