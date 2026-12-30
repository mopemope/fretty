package toneplan

import (
	"maps"
	"slices"

	"github.com/mopemope/fretty/internal/dsp"
)

const MaxFeedbackIssues = 3

// The host interprets the player's words. Only these observations reach
// the planner, never a free-form comment or an inferred live TUI slot.
type feedbackSource struct {
	RenderSettings
	Locked Locks `json:"locked,omitempty"`
	pick
	EditID *string `json:"edit_id"`
}

type feedbackRequest struct {
	feedbackSource
	Issues []string `json:"issues"`
}

type feedbackRule struct {
	control   string
	direction int
}

var feedbackRules = map[string]feedbackRule{
	"boomy": {"bass_db", -1}, "thin": {"bass_db", 1},
	"buried": {"middle_db", 1}, "too_mid_forward": {"middle_db", -1},
	"harsh": {"treble_db", -1}, "dull": {"treble_db", 1},
	"too_distorted": {"amp_gain_db", -1}, "too_clean": {"amp_gain_db", 1},
	"too_much_amp_gain": {"gain_db", -1}, "too_little_amp_gain": {"gain_db", 1},
	"too_much_presence": {"presence_db", -1}, "too_little_presence": {"presence_db", 1},
	"too_much_resonance": {"resonance_db", -1}, "too_little_resonance": {"resonance_db", 1},
	"gate_cuts_tail": {"gate_threshold_db", -1}, "gate_leaks_noise": {"gate_threshold_db", 1},
	"too_compressed": {"compressor.threshold_db", 1}, "too_dynamic": {"compressor.threshold_db", -1},
	"too_much_drive": {"drive.gain_db", -1}, "too_little_drive": {"drive.gain_db", 1},
	"drive_too_bright": {"drive.tone_hz", -1}, "drive_too_dark": {"drive.tone_hz", 1},
	"too_much_tremolo": {"tremolo.depth_percent", -1}, "too_little_tremolo": {"tremolo.depth_percent", 1},
	"too_much_delay": {"delay.mix", -1}, "too_little_delay": {"delay.mix", 1},
	"too_much_chorus": {"chorus.mix", -1}, "too_little_chorus": {"chorus.mix", 1},
	"too_much_room": {"room.mix", -1}, "too_little_room": {"room.mix", 1},
}

func FeedbackIssues() []string { return slices.Sorted(maps.Keys(feedbackRules)) }

func (q feedbackSource) valid() bool {
	if !q.validRender() {
		return false
	}
	if q.EditID != nil {
		if !editID.MatchString(*q.EditID) || q.Base != nil || q.Batch != nil || q.Slot != nil {
			return false
		}
	} else if !q.pick.valid() {
		return false
	}
	return true
}

func (q feedbackRequest) valid() bool {
	if !q.feedbackSource.valid() || len(q.Issues) < 1 || len(q.Issues) > MaxFeedbackIssues {
		return false
	}
	seen := map[string]int{}
	for _, issue := range q.Issues {
		rule, ok := feedbackRules[issue]
		if !ok || seen[rule.control] != 0 {
			return false
		}
		seen[rule.control] = rule.direction
	}
	// IN and GAIN both drive the same NAM. Clarify opposing requests.
	return seen["amp_gain_db"]*seen["gain_db"] >= 0
}

// FeedbackChange reports the original setting and the new values in variant order.
type FeedbackChange struct {
	Issue   string    `json:"issue"`
	Control string    `json:"control"`
	Before  float32   `json:"before"`
	After   []float32 `json:"after"`
}

type adjustmentStatus int

const (
	adjusted adjustmentStatus = iota
	inactive
	limited
)

// A failed adjustment invalidates the entire variant. Never turn a
// disabled effect on, remove one, or turn Gate off by crossing zero.
func (r feedbackRule) adjust(v *ToneSettings, amount int) (before, after float32, status adjustmentStatus) {
	step := r.direction * amount
	adjustInt := func(p *int, low, high int) (float32, float32, adjustmentStatus) {
		old := *p
		if old+step < low || old+step > high {
			return 0, 0, limited
		}
		*p += step
		return float32(old), float32(*p), adjusted
	}
	mix := func(p *float32) (float32, float32, adjustmentStatus) {
		old := *p
		if old == 0 {
			return 0, 0, inactive
		}
		// For quiet effects, keep at least half of the original wet signal.
		percent := old * 100
		delta := min(3, percent/4)
		next := min(100, percent+float32(step)*delta) / 100
		if next == old || next == 0 {
			return 0, 0, limited
		}
		*p = next
		return old, next, adjusted
	}
	if field, limit, _ := v.Controls.knob(r.control); field != nil {
		return adjustInt(field, -limit, limit)
	}
	switch r.control {
	case "bass_db":
		return adjustInt(&v.Bass, -15, 15)
	case "middle_db":
		return adjustInt(&v.Middle, -15, 15)
	case "treble_db":
		return adjustInt(&v.Treble, -15, 15)
	case "amp_gain_db":
		return adjustInt(&v.Gain, dsp.MinGainDB, dsp.MaxGainDB)
	case "gate_threshold_db":
		if v.Gate == 0 {
			return 0, 0, inactive
		}
		return adjustInt(&v.Gate, -100, -1)
	case "compressor.threshold_db":
		if !v.FX.Compressor.Enabled || v.FX.Compressor.Ratio == 1 {
			return 0, 0, inactive
		}
		step *= 2
		return adjustInt(&v.FX.Compressor.Threshold, dsp.MinCompressorThresholdDB, 0)
	case "drive.gain_db", "drive.tone_hz":
		if !v.FX.Drive.Enabled {
			return 0, 0, inactive
		}
		if r.control == "drive.gain_db" {
			return adjustInt(&v.FX.Drive.GainDB, 0, 30)
		}
		step *= 500
		return adjustInt(&v.FX.Drive.ToneHz, 500, 16000)
	case "tremolo.depth_percent":
		if !v.FX.Tremolo.Enabled {
			return 0, 0, inactive
		}
		step *= 5
		return adjustInt(&v.FX.Tremolo.Depth, 1, 100)
	case "delay.mix":
		return mix(&v.FX.Delay.Mix)
	case "chorus.mix":
		return mix(&v.FX.Chorus.Mix)
	case "room.mix":
		return mix(&v.FX.Room.Mix)
	}
	return 0, 0, inactive
}

func (q feedbackSource) withBase(compare func(PlanSpec, ToneSettings) Result) Result {
	var edit *sharedEdit
	if q.EditID != nil {
		v, ok := selectedEdit(*q.EditID)
		if !ok {
			return editUnavailable()
		}
		q.Base, edit = &v.Plan, &v
	}
	var queue proposalSnapshot
	base, err := queue.selectPlan(q.pick)
	if err != nil {
		return Failure(err)
	}
	if _, err := base.annotated(); err != nil {
		return Failure(err)
	}
	original, err := base.controls()
	if err != nil {
		return Failure(err)
	}
	r := compare(base, original)
	r.edit = edit
	return r.CheckEdit()
}

func (q feedbackRequest) run(evaluate func([]PlanSpec) Result) Result {
	for _, issue := range q.Issues {
		if name := q.Locked.conflict(feedbackRules[issue].control); name != "" {
			return lockedControl(name)
		}
	}
	return q.withBase(func(base PlanSpec, original ToneSettings) Result {
		return q.compare(base, original, evaluate)
	})
}

func (q feedbackRequest) compare(base PlanSpec, original ToneSettings, evaluate func([]PlanSpec) Result) Result {
	specs := []PlanSpec{original.snapshot(base)}
	changes := make([]FeedbackChange, len(q.Issues))
variants:
	for amount := 1; amount <= 2; amount++ {
		v := original
		values := make([]float32, len(q.Issues))
		for i, issue := range q.Issues {
			rule := feedbackRules[issue]
			before, after, status := rule.adjust(&v, amount)
			switch status {
			case inactive:
				return Result{Version: 1, Code: "inactive_control", Hints: []string{"Check " + rule.control + " on the selected sound. Only an active control can be adjusted."}}
			case limited:
				if amount == 1 {
					return Failure(outOfRange)
				}
				break variants
			}
			if amount == 1 {
				changes[i] = FeedbackChange{Issue: issue, Control: rule.control, Before: before}
			} else if after == changes[i].After[0] {
				break variants
			}
			values[i] = after
		}
		for i, value := range values {
			changes[i].After = append(changes[i].After, value)
		}
		specs = append(specs, v.snapshot(base))
	}
	r := evaluate(specs)
	if len(r.Measurements) == 0 {
		return r
	}
	var conflict, duplicate bool
	// Delete backwards so each surviving plan, measurement and adjustment
	// still corresponds to the same candidate. The original is always first.
	for i := len(r.Measurements) - 1; i > 0; i-- {
		if gainConflict(r.Measurements[0], r.Measurements[i]) {
			conflict = true
		} else if same := r.Measurements[i].IdenticalTo; same != 0 {
			// An identical earlier variant may itself be ineligible. The first
			// identical render is the reference whenever the reference matches.
			if gainConflict(r.Measurements[0], r.Measurements[same-1]) {
				r.Measurements[i].IdenticalTo = 0
				continue
			}
			duplicate = true
		} else {
			continue
		}
		r.Measurements = slices.Delete(r.Measurements, i, i+1)
		r.Plans = slices.Delete(r.Plans, i, i+1)
		for j := range changes {
			changes[j].After = slices.Delete(changes[j].After, i-1, i)
		}
		r.Count--
	}
	if conflict {
		r.noteGainConflict()
		r.warnMeasurements(0)
	}
	if duplicate {
		if !conflict && !switchesAutoTrim(r.Plans) {
			r.Hints = slices.DeleteFunc(r.Hints, func(h string) bool { return h == AutoTrimHint })
		}
		r.Hints = append(r.Hints, "Identical stereo output on this input. Redundant adjustments omitted. A different performance may respond differently.")
	}
	if r.Count == 1 {
		if r.Code == "ok" {
			r.Code = "no_measurable_change"
		}
		r.Plans = nil
		r.Measurements[0].Sections = nil
		r.Measurements[0].Trim = nil
		return r
	}
	r.compactComparison(nil)
	r.Feedback = changes
	if r.Code != "ok" {
		return r
	}
	r.Hints = append(r.Hints, "Compare each change against the first sound. Check level separately from tone. Confirm by ear before choosing.")
	if len(specs) == 2 {
		r.Hints = append(r.Hints, "Only the smaller adjustment fits the available range.")
	}
	return r
}
