package toneplan

import (
	"context"
	"math"
	"slices"
	"sync"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/riff"
)

type Channel struct {
	Peak      float64 `json:"sample_peak"`
	RMS       float64 `json:"rms"`
	Clips     int     `json:"clip_samples"`
	NonFinite int     `json:"non_finite"`
	Silent    bool    `json:"silent"`
}

// RenderDetails contains only the candidate-specific results of optional
// measurement settings. Shared settings stay on the top-level result.
type RenderDetails struct {
	OversampleDelayFrames *int `json:"oversample_delay_frames,omitempty"`

	InputTrim      string   `json:"input_trim,omitempty"`
	NAMInputGainDB *float64 `json:"nam_input_gain_db,omitempty"`
	AutoNAMDB      *float64 `json:"auto_nam_db,omitempty"`
	DelayFrames    int      `json:"delay_frames,omitzero"`
	Tail           *Tail    `json:"tail,omitempty"`
	ProbeFrames    int      `json:"probe_frames,omitzero"`
	BeyondPeak     float64  `json:"beyond_peak,omitzero"`
}

type Measurement struct {
	RenderDetails
	RigMatch     *RigMatch     `json:"rig_match,omitempty"`
	TargetCheck  *TargetCheck  `json:"target_check,omitempty"`
	IdenticalTo  int           `json:"identical_to,omitzero"`
	Crest        *float64      `json:"crest_db,omitempty"`
	Contrast     *float64      `json:"contrast_db,omitempty"`
	WindowLost   bool          `json:"window_signal_lost,omitzero"`
	Settings     *ToneSettings `json:"settings,omitempty"`
	Relative     *ToneDelta    `json:"vs_reference,omitempty"`
	LoudnessTrim *float64      `json:"loudness_trim_db,omitempty"`
	LUFS         *float64      `json:"integrated_lufs,omitempty"`
	TruePeak     float64       `json:"true_peak"`
	Sections     []Section     `json:"sections,omitempty"`
	Correlation  *float64      `json:"correlation,omitempty"`
	MonoRMS      float64       `json:"mono_rms"`
	Slot         int           `json:"stage_slot,omitzero"`
	Left         Channel       `json:"left"`
	Right        Channel       `json:"right"`
	Opposed      bool          `json:"negative_correlation"`
	Code         string        `json:"code"`
	Trim         *float64      `json:"audition_db,omitempty"`
}

// Accumulate in sample order, including across block boundaries. RMS is
// finalized once so small blocks do not get disproportionate weight.
type channelStats struct {
	peak, squares    float64
	clips, nonFinite int
}

func (c *channelStats) add(sample float32) {
	x := math.Abs(float64(sample))
	if math.IsNaN(x) || math.IsInf(x, 0) {
		c.nonFinite++
		return
	}
	c.peak = max(c.peak, x)
	c.squares += x * x
	if x >= 1 {
		c.clips++
	}
}

func (c channelStats) result(n int) Channel {
	return Channel{
		Peak:      c.peak,
		RMS:       math.Sqrt(c.squares / float64(max(1, n))),
		Clips:     c.clips,
		NonFinite: c.nonFinite,
		Silent:    c.peak == 0 && c.nonFinite == 0,
	}
}

type stereoStats struct {
	left, right channelStats
	dot, mono   float64
	frames      int
}

func (s *stereoStats) add(l, r []float32) {
	for i, x := range l {
		s.left.add(x)
		s.right.add(r[i])
		s.dot += float64(x) * float64(r[i])
		sum := (float64(x) + float64(r[i])) * .5
		s.mono += sum * sum
	}
	s.frames += len(l)
}

func (s stereoStats) result() Measurement {
	m := Measurement{Left: s.left.result(s.frames), Right: s.right.result(s.frames), Code: "ok"}
	switch {
	case m.Left.NonFinite+m.Right.NonFinite > 0:
		m.Code = "non_finite"
	case m.Left.Silent && m.Right.Silent:
		m.Code = "silent"
	default:
		m.Opposed = s.dot < 0
		m.MonoRMS = math.Sqrt(s.mono / float64(s.frames))
		if den := math.Sqrt(s.left.squares * s.right.squares); den > 0 {
			m.Correlation = new(max(-1., min(1., s.dot/den)))
		}
	}
	return m
}

func (m Measurement) level() float64 { return math.Hypot(m.Left.RMS, m.Right.RMS) / math.Sqrt2 }

// Limit the common target by both the quietest RMS and every channel's
// peak ceiling. No gain is applied to the preset or live controls.
func match(ms []Measurement) {
	target := math.MaxFloat64
	for _, m := range ms {
		if m.Code == "ok" {
			target = min(target, m.level()*min(1, .89/max(m.safetyPeak(), m.Left.Peak, m.Right.Peak)))
		}
	}
	for i, m := range ms {
		if m.Code == "ok" {
			ms[i].Trim = new(20 * math.Log10(min(1, target/m.level())))
		}
	}
}

func (m Measurement) safetyPeak() float64 {
	if m.Tail == nil {
		return m.TruePeak
	}
	return max(m.TruePeak, m.Tail.FullPeak)
}

// Classify proposal output after metering. Keep raw Rig diagnostics
// available even when they describe an overload.
func (m *Measurement) checkPeak() {
	if m.Code != "non_finite" && (m.safetyPeak() >= 1 || m.Left.Clips > 0 || m.Right.Clips > 0) {
		m.Code = "clipped"
	}
}

const (
	clippedHint   = "True peak reached full scale. Exclude clipped candidates and recheck at a lower level."
	silentHint    = "Exclude silent candidates. Check signal and Gate settings."
	referenceHint = "Reference unavailable. Choose a usable unclipped reference before comparing."
)

func (r *Result) warnMeasurements(ref int) {
	// Feedback may have removed a failed candidate after measuring it.
	r.Hints = slices.DeleteFunc(r.Hints, func(h string) bool { return h == clippedHint || h == silentHint || h == referenceHint })
	var clipped, silent bool
	for _, m := range r.Measurements {
		clipped = clipped || m.Code == "clipped"
		silent = silent || m.Code == "silent"
	}
	if clipped {
		r.Hints = append(r.Hints, clippedHint)
	}
	if silent {
		r.Hints = append(r.Hints, silentHint)
	}
	if r.Measurements[ref].Code != "ok" {
		r.Hints = append(r.Hints, referenceHint)
	}
}

func (opts renderContext) render(ctx context.Context, p config.Preset, capture stereo) Measurement {
	ready, err := opts.prepare(p)
	if err != nil {
		return Measurement{Code: "prepare_failed"}
	}
	var meter levelMeter
	m := ready.Mono
	row := measurePhrase(ctx, m, capture, nil, m.OversampleDelay(), &meter)
	if opts.tailFrames() > 0 && (row.Code == "ok" || row.Code == "silent") {
		n := len(evaluationRiff())
		tail := stereo{capture[0][n:], capture[1][n:]}
		// The phrase already flushed the fixed latency. Continue from its last frame.
		for i := 0; i < len(tail[0]); i += 128 {
			if ctx.Err() != nil {
				return Measurement{Code: "cancelled"}
			}
			end := min(i+128, len(tail[0]))
			if ok, muted := m.ProcessStereoGeneration(tail[0][i:end], tail[1][i:end], nil, 0); !ok || muted {
				return Measurement{Code: "processing_failed"}
			}
		}
		row.finishTail(ctx, m, p.Rig.FX.Delay, meter, tail)
	}
	opts.describe(&row, m)
	return row
}

// Keep the synthetic phrase private and read-only. Each render writes
// to its own stereo buffers and advances its own processor.
var evaluationRiff = sync.OnceValue(riff.Extended)

// MeasureRig consumes a fresh offline instance and never touches live controls.
func MeasureRig(ctx context.Context, m *dsp.Mono) Measurement {
	return measureRig(ctx, m, stereo{}, nil)
}

// MeasureRigBands adds a mono compatibility check without rendering twice.
func MeasureRigBands(ctx context.Context, m *dsp.Mono) (Measurement, dsp.MonoBands) {
	var meter dsp.MonoMeter
	v := measureRig(ctx, m, stereo{}, &meter)
	return v, meter.Finish()
}

func measureRig(ctx context.Context, m *dsp.Mono, capture stereo, mono *dsp.MonoMeter) Measurement {
	return measurePhrase(ctx, m, capture, mono, 0, new(levelMeter))
}

// Prime the fixed latency before the first measured frame, then flush the
// same number of zeros. Section boundaries stay on the input timeline.
func measurePhrase(ctx context.Context, m *dsp.Mono, capture stereo, mono *dsp.MonoMeter, delay int, meter *levelMeter) Measurement {
	dry := evaluationRiff()
	m.SetMuted(false)
	var l, r, last [128]float32
	if delay > 0 {
		if delay > len(l) {
			return Measurement{Code: "processing_failed"}
		}
		if ok, muted := m.ProcessStereoGeneration(l[:delay], r[:delay], dry[:delay], 0); !ok || muted {
			return Measurement{Code: "processing_failed"}
		}
	}
	var stats stereoStats
	var bands [2]bandState
	var sections []Section
	for _, part := range riff.Sections() {
		var section sectionStats
		for i := part.Start; i < part.End; i += len(l) {
			if ctx.Err() != nil {
				return Measurement{Code: "cancelled"}
			}
			n := min(len(l), part.End-i)
			src := dry[min(i+delay, len(dry)):]
			if len(src) < n {
				clear(last[:n])
				copy(last[:n], src)
				src = last[:n]
			}
			if ok, muted := m.ProcessStereoGeneration(l[:n], r[:n], src[:n], 0); !ok || muted {
				return Measurement{Code: "processing_failed"}
			}
			if capture[0] != nil {
				copy(capture[0][i:], l[:n])
				copy(capture[1][i:], r[:n])
			}
			if mono != nil {
				mono.Add(l[:n], r[:n])
			}
			stats.add(l[:n], r[:n])
			meter.add(l[:n], r[:n])
			for k := range n {
				section.add(l[k], r[k], part.End-part.Start, &bands)
			}
		}
		sections = append(sections, section.result(part.Name))
	}
	result := stats.result()
	if result.Code != "non_finite" {
		result.Sections = sections
		main := *meter
		result.LUFS, result.TruePeak = main.finish()
	}
	return result
}
func (m *Measurement) markDuplicate(out stereo, outputs []stereo, previous []Measurement) {
	if m.Code == "ok" {
		for j, prev := range outputs {
			if previous[j].Code == "ok" && slices.Equal(out[0], prev[0]) && slices.Equal(out[1], prev[1]) {
				m.IdenticalTo = j + 1
				break
			}
		}
	}
}

func Evaluate(c *library.Catalog, specs []PlanSpec, stage bool) Result {
	r := (&Resolver{Catalog: c}).evaluate(context.Background(), specs)
	if stage {
		r.Stage()
	}
	return r
}
func (a *Resolver) evaluate(ctx context.Context, specs []PlanSpec) Result {
	return a.evaluateWith(ctx, specs, RenderSettings{})
}

func (a *Resolver) evaluateWith(ctx context.Context, specs []PlanSpec, request RenderSettings) Result {
	return a.evaluateGroup(ctx, specs, request, false)
}

func (a *Resolver) evaluateGroup(ctx context.Context, specs []PlanSpec, request RenderSettings, guide bool) Result {
	r, presets := a.resolvePlans(ctx, specs)
	if r.Code != "ok" {
		return r
	}
	if !validComparison(r.Plans) {
		return Failure(Invalid)
	}
	opts, valid := r.beginPlanMeasurement(request, a.autoNAMDBu, r.Plans)
	if !valid {
		return Failure(Invalid)
	}
	presets, r = opts.checkShape(ctx, r, presets)
	if r.Code != "ok" {
		return r
	}
	// At most three four-second phrases plus bounded tails. Compare actual samples,
	// never rounded levels, and retain no audio beyond this evaluation.
	var outputs []stereo
	preview := opts.matchPreview(ctx, a.levelAudio, evaluationRiff(), "synthetic")
	for i, p := range presets {
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		var out stereo
		if len(presets) > 1 || opts.tailFrames() > 0 {
			n := len(evaluationRiff()) + opts.tailFrames()
			out = stereo{make([]float32, n), make([]float32, n)}
		}
		m := opts.render(ctx, p, out)
		m.checkPeak()
		// As with selected DI, a constant offset alone is not a usable
		// signal. Include changes that occur exactly at a section boundary.
		if m.Code == "ok" && !slices.ContainsFunc(m.Sections, func(s Section) bool {
			return s.AC > 0 || s.Mean != m.Sections[0].Mean
		}) {
			m.Code = "silent"
		}
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		preview.apply(&m)
		outputs = append(outputs, out)
		m.DelayFrames = request.delayFrames(p.Rig.FX.Delay)
		m.Settings = new(toneSettings(p.Rig.Master, p.Rig.Blocks[0].InDB, p.Rig.Gate, r.Plans[i].effects(), r.Plans[i].ampControls()))
		r.Measurements = append(r.Measurements, m)
	}
	if guide && opts.AutoNAM {
		outputs = r.filterGuide(outputs)
	}
	comparable := false
	for i := range r.Measurements {
		m := &r.Measurements[i]
		m.markDuplicate(outputs[i], outputs[:i], r.Measurements[:i])
		comparable = comparable || m.Code == "ok"
	}
	match(r.Measurements)
	ref := referenceIndex(r.Plans)
	r.warnMeasurements(ref)
	for i, m := range r.Measurements {
		if i != ref {
			r.Measurements[i].Relative = relative(m, r.Measurements[ref], ref+1)
		}
	}
	if !comparable {
		r.Code = "no_comparable_audio"
	} else if !guide && len(presets) != len(specs) {
		r.narrowedShape(r.Plans)
	}
	return r
}

// Stage publishes only a completed evaluation. The stdio event loop calls
// this after it has accepted the result, never from a cancellable worker.
func (r *Result) Stage() {
	// A measurement override is not a playback setting. Staging always
	// checks the original plans at the default handoff settings.
	if r.Render != nil || r.EffectiveRender != nil || r.StageCheck != nil || len(r.AuditionCheck) != 0 {
		*r = Failure(Invalid)
		r.Hints = []string{"For staging send the original plan result without measurement overrides."}
		return
	}
	if r.Code != "ok" || r.Batch != "" || len(r.Measurements) == 0 || len(r.Measurements) != len(r.Plans) {
		return
	}
	var eligible []PlanSpec
	for i, m := range r.Measurements {
		if m.Code == "ok" {
			eligible = append(eligible, r.Plans[i])
		}
	}
	if len(eligible) == 0 {
		return
	}
	id, err := store(eligible)
	if err != nil {
		r.Code = "handoff_failed"
		return
	}
	r.Batch = id
	slot := 0
	for i, m := range r.Measurements {
		if m.Code == "ok" {
			slot++
			r.Measurements[i].Slot = slot
		}
	}
}
