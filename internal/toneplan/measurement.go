package toneplan

import (
	"context"
	"slices"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

// RenderSettings belong to one comparison. Never embed them in a plan,
// change the saved Rig or inherit a previous request's settings.
type RenderSettings struct {
	NAMFactor    *int  `json:"nam_factor,omitzero"`
	AmpKnobDB    *int  `json:"amp_knob_db,omitzero"`
	AmpLevelTrim *bool `json:"amp_level_trim,omitzero"`
	AutoNAM      *bool `json:"auto_nam,omitzero"`
	TailMS       *int  `json:"tail_ms,omitzero"`
	BPM          *int  `json:"bpm,omitzero"`
	Drive2x      *bool `json:"drive_2x,omitzero"`
}

// EffectiveRender is the complete set of comparison options after defaults.
// Keep zero values visible even when only one option was requested.
type EffectiveRender struct {
	PerPlanAmp     bool    `json:"per_plan_amp,omitzero"`
	NAMFactor      int     `json:"nam_factor"`
	AmpKnobDB      int     `json:"amp_knob_db"`
	AmpLevelTrim   bool    `json:"amp_level_trim"`
	AmpLevelTrimDB float64 `json:"amp_level_trim_db"`
	AutoNAM        bool    `json:"auto_nam"`
	TailMS         int     `json:"tail_ms"`
	BPM            int     `json:"bpm"`
	Drive2x        bool    `json:"drive_2x"`
}

func (opts RenderSettings) effective() EffectiveRender {
	settings := EffectiveRender{NAMFactor: 1, BPM: dsp.DefaultDelayBPM}
	if opts.NAMFactor != nil {
		settings.NAMFactor = *opts.NAMFactor
	}
	if opts.AmpKnobDB != nil {
		settings.AmpKnobDB = *opts.AmpKnobDB
	}
	if opts.AmpLevelTrim != nil {
		settings.AmpLevelTrim = *opts.AmpLevelTrim
	}
	if settings.AmpKnobDB != 0 {
		settings.AmpLevelTrimDB = settings.ampGain().TrimDB()
	}
	if opts.AutoNAM != nil {
		settings.AutoNAM = *opts.AutoNAM
	}
	if opts.BPM != nil {
		settings.BPM = *opts.BPM
	}
	if opts.TailMS != nil {
		settings.TailMS = *opts.TailMS
	}
	if opts.Drive2x != nil {
		settings.Drive2x = *opts.Drive2x
	}
	return settings
}

func (s EffectiveRender) ampGain() dsp.AmpGain {
	return dsp.AmpGain{DB: s.AmpKnobDB, Compensate: s.AmpLevelTrim}
}

func (opts RenderSettings) validRender() bool {
	s := opts.effective()
	return (s.NAMFactor == 1 || s.NAMFactor == 2 || s.NAMFactor == 4) &&
		s.ampGain().Valid() && s.BPM >= dsp.MinBPM && s.BPM <= dsp.MaxBPM && s.TailMS >= 0 && s.TailMS <= MaxTailMS
}

// The interface reference comes only from local config and is never
// serialized in either report.
type renderContext struct {
	EffectiveRender
	take    *rankTake
	device  *float64
	request RenderSettings
}

// Use the same settings for every candidate. Preserve the sparse request
// and leave the reports out of legacy responses and plan handoffs.
func (r *Result) beginMeasurement(opts RenderSettings, device *float64) renderContext {
	s := opts.context(device)
	s.report(r)
	return s
}

// With saved controls the two gain options are ambiguous, even at zero.
// The same plan settings reach the default staging render unchanged.
func (r *Result) beginPlanMeasurement(opts RenderSettings, device *float64, plans []PlanSpec) (renderContext, bool) {
	perPlan := slices.ContainsFunc(plans, func(p PlanSpec) bool { return p.Controls != nil })
	if perPlan && (opts.AmpKnobDB != nil || opts.AmpLevelTrim != nil) {
		return renderContext{}, false
	}
	s := r.beginMeasurement(opts, device)
	if perPlan {
		r.reportPlanAmp()
	}
	return s, true
}

// Matching can create saved controls even when the input used a flat plan.
func (r *Result) reportPlanAmp() {
	if r.EffectiveRender != nil && !r.EffectiveRender.PerPlanAmp {
		r.EffectiveRender.PerPlanAmp = true
		r.StageCheck.Defaults.PerPlanAmp = true
		r.AuditionCheck = r.EffectiveRender.auditionCheck()
	}
}

func (opts RenderSettings) context(device *float64) renderContext {
	return renderContext{EffectiveRender: opts.effective(), device: device, request: opts}
}

func (s renderContext) report(r *Result) {
	if s.request != (RenderSettings{}) {
		r.Render = &s.request
		r.EffectiveRender = &s.EffectiveRender
		r.StageCheck = s.stageCheck()
		r.AuditionCheck = s.auditionCheck()
	}
}

// StageCheck describes the independent preflight, not the live session.
// Compare controls, not derived trim dB or the presence of a request key.
type StageCheck struct {
	Source   string          `json:"source"`
	Defaults EffectiveRender `json:"defaults"`
	Changed  []string        `json:"changed"`
}

func (s EffectiveRender) stageCheck() *StageCheck {
	d := RenderSettings{}.effective()
	c := &StageCheck{Source: "synthetic_riff", Defaults: d}
	add := func(key string, changed bool) {
		if changed {
			c.Changed = append(c.Changed, key)
		}
	}
	add("nam_factor", s.NAMFactor != d.NAMFactor)
	add("auto_nam", s.AutoNAM != d.AutoNAM)
	add("amp_knob_db", s.AmpKnobDB != d.AmpKnobDB)
	add("amp_level_trim", s.AmpLevelTrim != d.AmpLevelTrim)
	add("drive_2x", s.Drive2x != d.Drive2x)
	add("bpm", s.BPM != d.BPM)
	add("tail_ms", s.TailMS != d.TailMS)
	return c
}

// AuditionItem is a reminder for the player. Target is the comparison
// value (integer or boolean), never a reading from a live device.
type AuditionItem struct {
	Setting string `json:"setting"`
	Target  any    `json:"target"`
	Verify  string `json:"verify"`
}

func (s EffectiveRender) auditionCheck() []AuditionItem {
	// Include defaults too. A session or draft can differ even when the
	// comparison matches staging. tail_ms only bounds the offline analysis.
	items := []AuditionItem{
		{"auto_nam", s.AutoNAM, "While muted, compare input trim with the candidate. Local calibration and stage IN determine actual trim."},
		{"amp_knob_db", s.AmpKnobDB, "Check Amp GAIN separately from IN. AI and F4 start at 0 dB. Never repeat gain folded into a shared edit."},
		{"amp_level_trim", s.AmpLevelTrim, "Check Level trim on GAIN. AI and F4 start with trim off."},
		{"nam_factor", s.NAMFactor, "Verify the actual factor on MODEL. AI starts at 1x. Higher factors on saved Rigs can fall back."},
		{"drive_2x", s.Drive2x, "AI starts at 1x. Library F4 keeps draft quality. Check even with Drive off for latency."},
		{"bpm", s.BPM, "For synced Delay, check the session tempo in F10 Rhythm."},
	}
	if s.PerPlanAmp {
		items = slices.Replace(items, 1, 3, AuditionItem{"amp_controls", "per_plan", "Check GAIN, Level trim, Presence and Resonance for each plan, independently of IN. Older plans start at zero with trim off."})
	}
	return items
}

func (s EffectiveRender) tailFrames() int {
	return s.TailMS * 48
}

// Report the actual tap after subdivision rounding. The plan's time_ms
// remains the fallback for unsynced playback.
func (opts RenderSettings) delayFrames(d dsp.Delay) int {
	if opts.BPM == nil || !d.Enabled {
		return 0
	}
	return d.Frames(*opts.BPM)
}

func (s renderContext) prepare(p config.Preset) (*library.Ready, error) {
	rig := *p.Rig
	rig.Drive2x = s.Drive2x
	// Plan resolution always puts the amp first. Keep stage IN and its
	// calibration independent of GAIN, including for a shared base.
	if gain := s.ampGain(); gain != (dsp.AmpGain{}) {
		rig.Blocks = slices.Clone(rig.Blocks)
		rig.Blocks[0].AmpGain = gain
	}
	p.Rig = &rig
	ready, err := library.PrepareAtFactor(p, s.BPM, s.NAMFactor)
	if err == nil && s.AutoNAM {
		ready.Mono.ApplyAutoNAM(s.device)
	}
	return ready, err
}

func (s renderContext) describe(row *Measurement, m *dsp.Mono) {
	if s.request.NAMFactor != nil {
		row.OversampleDelayFrames = new(m.OversampleDelay())
	}
	if s.AutoNAM {
		row.InputTrim = m.InputTrimLabel()
		row.AutoNAMDB = new(m.Correction(0).Input)
		// IN and GAIN both precede inference. Level trim acts only on its output.
		amp := m.Settings().Blocks[0]
		row.NAMInputGainDB = new(float64(amp.InDB+amp.AmpGain.DB) + *row.AutoNAMDB)
	}
}

func (row *Measurement) finishTail(ctx context.Context, m *dsp.Mono, d dsp.Delay, meter levelMeter, tail stereo) {
	if err := row.meterTail(meter, tail); err != nil {
		*row = Measurement{Code: "non_finite"}
		return
	}
	if err := row.probeDelay(ctx, m, d, m.DelayTempo()); err != nil {
		*row = Measurement{Code: "processing_failed"}
		return
	}
	row.checkPeak()
}
