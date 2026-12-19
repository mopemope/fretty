package toneplan

import (
	"maps"
	"slices"
)

// Gain drives the NAM. The three EQ bands follow the chain. A zero gate
// value means off. These are starting points, independent of capture metadata.
type voicing struct {
	name                             string
	gain, bass, middle, treble, gate int
}

var styles = map[string][2]voicing{
	"clean":     {{"Clear", -3, -1, 0, 1, 0}, {"Soft", -4, 1, 1, -1, 0}},
	"warm":      {{"Round", -2, 1, 2, -2, 0}, {"Mellow", -3, 1, 1, -3, 0}},
	"bright":    {{"Chime", -2, -1, 0, 2, 0}, {"Sparkle", -3, -2, -1, 3, 0}},
	"crunch":    {{"Bite", 1, -1, 1, 1, -60}, {"Thick", 2, 1, 2, -1, -60}},
	"blues":     {{"Edge", 1, -1, 2, -1, 0}, {"Velvet", 0, 1, 2, -2, 0}},
	"jazz":      {{"Hollow", -4, 1, 2, -3, 0}, {"Dark", -5, 2, 1, -4, 0}},
	"funk":      {{"Snap", -3, -2, -1, 2, -60}, {"Cut", -2, -2, 1, 2, -60}},
	"rock":      {{"Punch", 2, -1, 2, 1, -55}, {"Body", 2, 1, 2, 0, -55}},
	"hard_rock": {{"Drive", 3, -1, 2, 1, -52}, {"Riff", 2, -2, 1, 2, -52}},
	"metal":     {{"Tight", 3, -2, -1, 1, -48}, {"Scoop", 2, 0, -3, 2, -48}},
	"lead":      {{"Focus", 2, -2, 3, 0, -62}, {"Smooth", 3, -1, 2, -2, -62}},
}

// Styles is also the enum advertised by the MCP tools.
func Styles() []string { return slices.Sorted(maps.Keys(styles)) }

func comparison(base PlanSpec, style string) []PlanSpec {
	if style == "" {
		bass, treble := base, base
		bass.Bass, treble.Treble = -2, -2
		return []PlanSpec{base, bass, treble}
	}
	plans := make([]PlanSpec, 0, 3)
	for _, v := range styles[style] {
		s := base
		s.Version, s.Style, s.Variant = 3, style, v.name
		s.Gain, s.Bass, s.Middle, s.Treble, s.GateDB = v.gain, v.bass, v.middle, v.treble, v.gate
		plans = append(plans, s)
	}
	return append(plans, base)
}

// Named variants must carry the settings we generated. Manual v3 plans
// leave both labels empty. Never display caller-supplied labels as advice.
func (s PlanSpec) validVoice() bool {
	if s.Style == "" {
		return s.Variant == ""
	}
	pair, ok := styles[s.Style]
	return ok && slices.Contains(pair[:], voicing{s.Variant, s.Gain, s.Bass, s.Middle, s.Treble, s.GateDB})
}
