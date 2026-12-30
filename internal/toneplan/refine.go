package toneplan

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

const MaxSteps = 8

var (
	baseUnavailable = errors.New("base_unavailable")
	outOfRange      = errors.New("adjustment_out_of_range")
)

type Adjustment struct {
	Field string `json:"field"`
	Delta int    `json:"delta_db"`
}

func RefineFields() []string {
	return []string{"bass_db", "middle_db", "treble_db", "amp_gain_db", "gate_threshold_db", "gain_db", "presence_db", "resonance_db"}
}

// Keep the public field names and range checks identical across
// explicit refinement and feedback. amp_gain_db is the separate stage IN.
func (c *AmpControls) knob(field string) (*int, int, string) {
	switch field {
	case "gain_db":
		return &c.GainDB, dsp.MaxAmpGainDB, "Amp GAIN"
	case "presence_db":
		return &c.Presence, dsp.MaxAmpToneDB, "Presence"
	case "resonance_db":
		return &c.Resonance, dsp.MaxAmpToneDB, "Resonance"
	}
	return nil, 0, ""
}

// Each plan carries the final amp_controls so existing rendering, history
// and handoff paths read the exact same settings. A neutral edit can drop
// back to a custom v3/v4. Keep all earlier steps, including named EQ edits.
func (s PlanSpec) withAdjustment(step Adjustment) (PlanSpec, error) {
	s.Version = max(2, s.Version)
	c := s.ampControls()
	if value, limit, _ := c.knob(step.Field); value != nil {
		*value += step.Delta
		if *value < -limit || *value > limit {
			return PlanSpec{}, outOfRange
		}
		s.Style, s.Variant = "", ""
		s.Version, s.Controls = 5, &c
		if c == (AmpControls{}) {
			s.Version, s.Controls = 3, nil
			if s.FX != nil {
				s.Version = 4
			}
		}
	}
	s.Steps = append(slices.Clip(s.Steps), step)
	s.Reason, s.Warnings = "", nil
	return s, nil
}

type Refinement struct {
	Locked Locks     `json:"locked,omitempty"`
	Base   *PlanSpec `json:"base,omitempty"`
	Batch  *string   `json:"batch,omitempty"`
	Slot   *int      `json:"stage_slot,omitempty"`
	Field  string    `json:"field"`
	Deltas []int     `json:"deltas_db"`
}

// Refine keeps the selected plan as a control. Each variant forks from it,
// never from the previous variant. Plan resolves every asset again.
func Refine(c *library.Catalog, r Refinement) Result {
	return r.variants(context.Background(), &Resolver{Catalog: c}, false, false)
}

func (r Refinement) variants(ctx context.Context, resolver *Resolver, coordinated, autoNAM bool) Result {
	if _, ok := shapes[r.Field]; ok != coordinated {
		return Failure(Invalid)
	}
	if len(r.Deltas) < 1 || len(r.Deltas) > 2 || len(r.Deltas) == 2 && r.Deltas[0] == r.Deltas[1] {
		return Failure(Invalid)
	}
	if !coordinated && !slices.Contains(RefineFields(), r.Field) {
		return Failure(Invalid)
	}
	for _, d := range r.Deltas {
		if d == 0 || d < -3 || d > 3 {
			return Failure(Invalid)
		}
	}
	if name := r.Locked.conflict(r.Field); name != "" {
		return lockedControl(name)
	}
	var queue proposalSnapshot
	base, err := queue.selectPlan(pick{Base: r.Base, Batch: r.Batch, Slot: r.Slot})
	if err != nil {
		return Failure(err)
	}
	if len(base.Steps) >= MaxSteps {
		return Failure(Invalid)
	}
	specs := []PlanSpec{base}
	for _, d := range r.Deltas {
		next, err := base.withAdjustment(Adjustment{r.Field, d})
		if err != nil {
			return Failure(err)
		}
		specs = append(specs, next)
	}
	result, presets := resolver.resolvePlans(ctx, specs)
	if result.Code == "ok" && autoNAM {
		opts := RenderSettings{AutoNAM: &autoNAM}.context(resolver.autoNAMDBu)
		_, result = opts.checkShape(ctx, result, presets)
	}
	return result
}

// Settings returns final EQ, NAM input gain, Gate and reason without resolving assets. Validate
// intermediate settings too, including steps supplied via evaluate or F4.
func (s PlanSpec) Settings() (dsp.Master, int, dsp.Gate, string, error) {
	m := dsp.Master{Bass: s.Bass, Middle: s.Middle, Treble: s.Treble}
	gate := dsp.DefaultGate()
	gain := s.Gain
	if !s.validAmpControls() || !s.validEffects() {
		return m, gain, gate, "", Invalid
	}
	switch s.Version {
	case 1:
		if s.Steps != nil {
			return m, gain, gate, "", Invalid
		}
	case 2:
		if len(s.Steps) == 0 || len(s.Steps) > MaxSteps {
			return m, gain, gate, "", Invalid
		}
	case 3, 4, 5:
		if !s.validVoice() || len(s.Steps) > MaxSteps {
			return m, gain, gate, "", Invalid
		}
		if s.GateDB != 0 {
			gate.Enabled = true
			gate.Threshold = s.GateDB
		}
	default:
		return m, gain, gate, "", Invalid
	}
	if s.Version < 3 && (s.Middle != 0 || s.GateDB != 0 || s.Style != "" || s.Variant != "" ||
		s.Bass != 0 && s.Treble != 0 || gain != 0 && (s.Bass != 0 || s.Treble != 0)) {
		return m, gain, gate, "", Invalid
	}
	reason := "基準"
	switch {
	case s.Style != "":
		reason = s.Style + " / " + s.Variant
	case s.Version == 5:
		reason = "独立アンプ設定"
	case s.Version == 4:
		reason = "Gain・EQ・Gate・FX の組み合わせ"
	case s.Version == 3:
		reason = "Gain・EQ・Gate の組み合わせ"
	case s.Bass != 0:
		reason = "最終 EQ で低域の量を比較"
	case s.Treble != 0:
		reason = "最終 EQ で高域の刺さりを比較"
	case gain != 0:
		reason = "アンプの歪み量を比較"
	}
	valid := func() bool {
		return m.Bass >= -15 && m.Bass <= 15 && m.Middle >= -15 && m.Middle <= 15 &&
			m.Treble >= -15 && m.Treble <= 15 && gain >= dsp.MinGainDB && gain <= dsp.MaxGainDB && gate.Threshold >= -100 && gate.Threshold < 0
	}
	if !valid() {
		return m, gain, gate, "", Unsupported
	}
	// Unlike IN and EQ, saved amp controls already include their edits.
	// Walk these steps backwards to validate every intermediate position.
	amp := s.ampControls()
	for i := len(s.Steps) - 1; i >= 0; i-- {
		step := s.Steps[i]
		if step.Delta == 0 || step.Delta < -3 || step.Delta > 3 {
			return m, gain, gate, "", Invalid
		}
		if field, limit, _ := amp.knob(step.Field); field != nil {
			if s.Version < 3 || s.Style != "" {
				return m, gain, gate, "", Invalid
			}
			*field -= step.Delta
			if *field < -limit || *field > limit {
				return m, gain, gate, "", outOfRange
			}
		}
	}
	for _, step := range s.Steps {
		var target *int
		var label string
		switch step.Field {
		case "bass_db":
			target, label = &m.Bass, "最終 EQ 低域"
		case "middle_db":
			target, label = &m.Middle, "最終 EQ 中域"
		case "treble_db":
			target, label = &m.Treble, "最終 EQ 高域"
		case "gate_threshold_db":
			if !gate.Enabled {
				return m, gain, gate, "", Invalid
			}
			target, label = &gate.Threshold, "Gate 閾値"
		case "amp_gain_db":
			target, label = &gain, "NAM 入力"
		default:
			if field, _, name := amp.knob(step.Field); field != nil {
				target, label = field, name
				break
			}
			v, ok := shapes[step.Field]
			if !ok || step.Delta < 1 {
				return m, gain, gate, "", Invalid
			}
			gain += v.gain * step.Delta
			m.Bass += v.bass * step.Delta
			m.Middle += v.middle * step.Delta
			m.Treble += v.treble * step.Delta
			reason = fmt.Sprintf("%s %d dB（NAM 入力 %+d、最終 EQ %+d/%+d/%+d dB）", step.Field, step.Delta, gain, m.Bass, m.Middle, m.Treble)
		}
		if target != nil {
			*target += step.Delta
			reason = fmt.Sprintf("%s %+d dB（調整後 %+d dB）", label, step.Delta, *target)
		}
		if !valid() {
			return m, gain, gate, "", outOfRange
		}
	}
	return m, gain, gate, reason, nil
}

func (s PlanSpec) sameAssets(other PlanSpec) bool {
	return s.Amp == other.Amp && (s.Cab == nil && other.Cab == nil ||
		s.Cab != nil && other.Cab != nil && *s.Cab == *other.Cab)
}

// A refined comparison must have the shape returned by Refine. Individual
// validation cannot catch a swapped control or an edit to an earlier step.
// Check before measurement, since Stage later removes ineligible slots.
func validComparison(plans []PlanSpec) bool {
	if !slices.ContainsFunc(plans, func(s PlanSpec) bool { return len(s.Steps) > 0 }) {
		return true
	}
	if len(plans) < 2 {
		return false
	}
	base := plans[0]
	n := len(base.Steps)
	var first Adjustment
	for i, p := range plans[1:] {
		if len(p.Steps) != n+1 || !slices.Equal(p.Steps[:n], base.Steps) {
			return false
		}
		edit := p.Steps[n]
		want, err := base.withAdjustment(edit)
		if err != nil || p.Version != want.Version || !p.sameAssets(want) ||
			p.ampControls() != want.ampControls() || p.effects() != want.effects() || p.Style != want.Style || p.Variant != want.Variant || p.GateDB != want.GateDB || p.Middle != want.Middle ||
			p.Bass != want.Bass || p.Treble != want.Treble || p.Gain != want.Gain {
			return false
		}
		if i == 0 {
			first = edit
		} else if edit.Field != first.Field || edit.Delta == first.Delta {
			return false
		}
	}
	return true
}
