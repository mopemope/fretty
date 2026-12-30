package toneplan

import (
	"context"
	"slices"
	"strings"
)

// The host interprets the reference. Labels are context only, never search
// terms, receipt data or instructions. Targets are not stored with plans.
type Target struct {
	Artist        string   `json:"artist,omitempty"`
	Song          string   `json:"song,omitempty"`
	Section       string   `json:"section,omitempty"`
	Era           string   `json:"era,omitempty"`
	Pickup        string   `json:"pickup,omitempty"`
	Effects       []string `json:"effects,omitempty"`
	AmpTerms      []string `json:"amp_terms,omitempty"`
	PreferredRole string   `json:"preferred_role,omitempty"`
	Style         string   `json:"style"`
	Gain          string   `json:"gain,omitempty"`
	Bass          string   `json:"bass,omitempty"`
	Middle        string   `json:"middle,omitempty"`
	Treble        string   `json:"treble,omitempty"`
	Attack        string   `json:"attack,omitempty"`
	Dynamics      string   `json:"dynamics,omitempty"`
	Sustain       string   `json:"sustain,omitempty"`
}

// TargetChoices supplies both the wire schema and runtime validation.
func TargetChoices() map[string][]string {
	return map[string][]string{
		"style":          Styles(),
		"preferred_role": {"amp_head", "amp_cab"},
		"gain":           {"clean", "crunch", "high"},
		"bass":           {"tight", "balanced", "full"},
		"middle":         {"scooped", "balanced", "forward"},
		"treble":         {"smooth", "balanced", "bright"},
		"attack":         {"soft", "moderate", "sharp"},
		"dynamics":       {"compressed", "moderate", "responsive"},
		"sustain":        {"short", "moderate", "long"},
	}
}

// Use broad directions only. Explicit traits override every style default.
func (t *Target) defaults() {
	if t.Gain == "" {
		switch t.Style {
		case "jazz", "clean", "funk":
			t.Gain = "clean"
		case "blues", "crunch", "rock":
			t.Gain = "crunch"
		case "metal", "hard_rock", "lead":
			t.Gain = "high"
		}
	}
	if t.Bass == "" && (t.Style == "metal" || t.Style == "funk" || t.Style == "hard_rock") {
		t.Bass = "tight"
	}
	if t.Middle == "" && (t.Style == "lead" || t.Style == "rock" || t.Style == "blues") {
		t.Middle = "forward"
	}
	if t.Treble == "" {
		switch t.Style {
		case "bright", "funk", "clean":
			t.Treble = "bright"
		case "warm", "jazz":
			t.Treble = "smooth"
		}
	}
	if t.Attack == "" && t.Style == "funk" {
		t.Attack = "sharp"
	}
	if t.Dynamics == "" && (t.Style == "clean" || t.Style == "blues") {
		t.Dynamics = "responsive"
	}
	if t.Sustain == "" && t.Style == "lead" {
		t.Sustain = "long"
	}
}

const MaxTargetTerms = 4

func (t Target) valid() bool {
	if t.Style == "" {
		return false
	}
	choices := TargetChoices()
	for field, value := range map[string]string{
		"style": t.Style, "preferred_role": t.PreferredRole, "gain": t.Gain,
		"bass": t.Bass, "middle": t.Middle, "treble": t.Treble,
		"attack": t.Attack, "dynamics": t.Dynamics, "sustain": t.Sustain,
	} {
		if value != "" && !slices.Contains(choices[field], value) {
			return false
		}
	}
	for _, s := range []string{t.Artist, t.Song, t.Era, t.Section, t.Pickup} {
		if clean(s) != s {
			return false
		}
	}
	for _, list := range [][]string{t.AmpTerms, t.Effects} {
		if len(list) > MaxTargetTerms {
			return false
		}
		for i, s := range list {
			if s == "" || clean(s) != s || strings.TrimSpace(s) != s || slices.Contains(list[:i], s) {
				return false
			}
		}
	}
	return true
}

func targetRequest(ctx context.Context, operation string, data []byte) Result {
	var t Target
	var req recommendRequest
	if operation == "recommend" {
		if Decode(data, &req) != nil || !req.validPairs() || !req.validRender() {
			return InvalidRequest(operation)
		}
		t = req.Target
	} else if Decode(data, &t) != nil {
		return InvalidRequest(operation)
	}
	if !t.valid() {
		return InvalidRequest(operation)
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	t.defaults()
	if operation == "target" {
		r := guidance("ready", "tone_recommend", "Pass target unchanged under target to tone_recommend. Pickup stays manual.")
		r.Target = &t
		suggestion, hint := t.suggestFX()
		r.FXSuggestion = suggestion
		if suggestion == nil {
			r.Hints = []string{hint}
			return r
		}
		r.Message += " FX suggestions are starting points. After choosing a base, pass target to tone_fx to compare them."
		if suggestion.RoomRole != "" {
			r.Hints = []string{"Confirm a separate local " + suggestion.RoomRole + " IR from tone_search before using tone_fx."}
		}
		return r
	}
	kind := "nam"
	if req.Heads != nil {
		kind = ""
	}
	cfg, c, err := catalog(ctx, kind)
	if err != nil {
		return Failure(err)
	}
	if req.Heads != nil {
		return t.recommendPairs(ctx, c, cfg.Audio, req.Heads, req.Cabs, req.RenderSettings)
	}
	return t.recommend(ctx, c, cfg.Audio, req.RenderSettings)
}
