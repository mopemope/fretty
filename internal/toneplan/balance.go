package toneplan

import (
	"math"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/riff"
)

// ToneSettings are the resolved controls after all edits, before any
// audition trim. Zero is the off value for Gate in the plan format.
type ToneSettings struct {
	Controls AmpControls `json:"amp_controls,omitzero"`
	FX       Effects     `json:"fx,omitzero"`
	Gain     int         `json:"amp_gain_db"`
	Bass     int         `json:"bass_db"`
	Middle   int         `json:"middle_db"`
	Treble   int         `json:"treble_db"`
	Gate     int         `json:"gate_threshold_db"`
}

func toneSettings(eq dsp.Master, gain int, gate dsp.Gate, fx Effects, controls AmpControls) ToneSettings {
	t := ToneSettings{Controls: controls, FX: fx, Gain: gain, Bass: eq.Bass, Middle: eq.Middle, Treble: eq.Treble}
	if gate.Enabled {
		t.Gate = gate.Threshold
	}
	return t
}

func (p PlanSpec) controls() (ToneSettings, error) {
	eq, gain, gate, _, err := p.Settings()
	return toneSettings(eq, gain, gate, p.effects(), p.ampControls()), err
}

type ToneDelta struct {
	Reference int      `json:"reference_candidate"`
	RMS       float64  `json:"rms_db"`
	Loudness  *float64 `json:"loudness_lu,omitempty"`
	Low       *float64 `json:"low_balance_db,omitempty"`
	Mid       *float64 `json:"mid_balance_db,omitempty"`
	High      *float64 `json:"high_balance_db,omitempty"`
}

// A style guide puts the flat control last. Refine and shape always put
// the selected plan first, even when it began as a named style.
func referenceIndex(plans []PlanSpec) int {
	if len(plans) == 3 && plans[0].Style != "" && plans[1].Style == plans[0].Style &&
		plans[2].Version == 1 && plans[2].Gain == 0 && plans[2].Bass == 0 && plans[2].Treble == 0 {
		return 2
	}
	return 0
}

// Reconstruct whole-phrase band energies. Sections have different lengths,
// and the overlapping filters do not sum to total power.
func bandEnergy(m Measurement) [3]float64 {
	var energy [3]float64
	parts := riff.Sections()
	if len(m.Sections) != len(parts) {
		return energy
	}
	for i, part := range parts {
		for k, power := range m.Sections[i].bandPower() {
			energy[k] += power * float64(part.End-part.Start)
		}
	}
	return energy
}

func relative(m, base Measurement, reference int) *ToneDelta {
	if m.Code != "ok" || base.Code != "ok" {
		return nil
	}
	d := relativeEnergy(m.level(), base.level(), bandEnergy(m), bandEnergy(base), reference)
	if d != nil && m.LUFS != nil && base.LUFS != nil {
		d.Loudness = new(*m.LUFS - *base.LUFS)
	}
	return d
}

func relativeEnergy(level, baseLevel float64, a, b [3]float64, reference int) *ToneDelta {
	if level == 0 || baseLevel == 0 {
		return nil
	}
	d := &ToneDelta{Reference: reference, RMS: 20 * math.Log10(level/baseLevel)}
	// Remove only the overall RMS difference. A missing band has no finite
	// ratio, so omit it instead of reporting a misleading zero dB change.
	balance := func(k int) *float64 {
		if a[k] == 0 || b[k] == 0 {
			return nil
		}
		return new(10*math.Log10(a[k]/b[k]) - d.RMS)
	}
	d.Low, d.Mid, d.High = balance(0), balance(1), balance(2)
	return d
}
