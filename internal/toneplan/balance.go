package toneplan

import (
	"math"

	"github.com/mopemope/fretty.go/internal/riff"
)

// ToneSettings are the resolved controls after all edits, before any
// audition trim. Zero is the off value for Gate in the plan format.
type ToneSettings struct {
	Gain   int `json:"amp_gain_db"`
	Bass   int `json:"bass_db"`
	Middle int `json:"middle_db"`
	Treble int `json:"treble_db"`
	Gate   int `json:"gate_threshold_db"`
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
		for k, rms := range m.Sections[i].Bands {
			energy[k] += rms * rms * float64(part.End-part.Start)
		}
	}
	return energy
}

func relative(m, base Measurement, reference int) *ToneDelta {
	if m.Code != "ok" || base.Code != "ok" || m.level() == 0 || base.level() == 0 {
		return nil
	}
	d := &ToneDelta{Reference: reference, RMS: 20 * math.Log10(m.level()/base.level())}
	if m.LUFS != nil && base.LUFS != nil {
		d.Loudness = new(*m.LUFS - *base.LUFS)
	}
	// Remove only the overall RMS difference. A missing band has no finite
	// ratio, so omit it instead of reporting a misleading zero dB change.
	a, b := bandEnergy(m), bandEnergy(base)
	balance := func(k int) *float64 {
		if a[k] == 0 || b[k] == 0 {
			return nil
		}
		return new(10*math.Log10(a[k]/b[k]) - d.RMS)
	}
	d.Low, d.Mid, d.High = balance(0), balance(1), balance(2)
	return d
}
