package toneplan

import (
	"context"
	"math"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/riff"
)

type Channel struct {
	Peak      float64 `json:"sample_peak"`
	RMS       float64 `json:"rms"`
	Clips     int     `json:"clip_samples"`
	NonFinite int     `json:"non_finite"`
	Silent    bool    `json:"silent"`
}
type Measurement struct {
	Slot    int      `json:"stage_slot,omitzero"`
	Left    Channel  `json:"left"`
	Right   Channel  `json:"right"`
	Opposed bool     `json:"negative_correlation"`
	Code    string   `json:"code"`
	Trim    *float64 `json:"audition_db,omitempty"`
}

func channel(samples []float32) Channel {
	var c Channel
	for _, sample := range samples {
		x := math.Abs(float64(sample))
		if math.IsNaN(x) || math.IsInf(x, 0) {
			c.NonFinite++
			continue
		}
		c.Peak = max(c.Peak, x)
		c.RMS += x * x
		if x >= 1 {
			c.Clips++
		}
	}
	c.RMS = math.Sqrt(c.RMS / float64(max(1, len(samples))))
	c.Silent = c.Peak == 0 && c.NonFinite == 0
	return c
}
func measure(l, r []float32) Measurement {
	m := Measurement{Left: channel(l), Right: channel(r), Code: "ok"}
	switch {
	case m.Left.NonFinite+m.Right.NonFinite > 0:
		m.Code = "non_finite"
	case m.Left.Silent && m.Right.Silent:
		m.Code = "silent"
	default:
		var dot float64
		for i, x := range l {
			dot += float64(x) * float64(r[i])
		}
		m.Opposed = dot < 0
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
			target = min(target, m.level()*min(1, .89/max(m.Left.Peak, m.Right.Peak)))
		}
	}
	for i, m := range ms {
		if m.Code == "ok" {
			ms[i].Trim = new(20 * math.Log10(min(1, target/m.level())))
		}
	}
}
func render(ctx context.Context, p config.Preset, dry []float32) Measurement {
	ready, err := library.Prepare(p)
	if err != nil {
		return Measurement{Code: "prepare_failed"}
	}
	m := ready.Mono
	m.SetMuted(false)
	l, r := make([]float32, len(dry)), make([]float32, len(dry))
	for i := 0; i < len(dry); i += 128 {
		if ctx.Err() != nil {
			return Measurement{Code: "cancelled"}
		}
		j := min(i+128, len(dry))
		if ok, muted := m.ProcessStereoGeneration(l[i:j], r[i:j], dry[i:j], 0); !ok || muted {
			return Measurement{Code: "processing_failed"}
		}
	}
	return measure(l, r)
}
func Evaluate(c *library.Catalog, specs []PlanSpec, stage bool) Result {
	r := (&Resolver{Catalog: c}).evaluate(context.Background(), specs)
	if stage {
		r.Stage()
	}
	return r
}
func (a *Resolver) evaluate(ctx context.Context, specs []PlanSpec) Result {
	r, presets := a.resolvePlans(ctx, specs)
	if r.Code != "ok" {
		return r
	}
	if !validComparison(r.Plans) {
		return Failure(Invalid)
	}
	dry := riff.Dry()
	comparable := false
	for _, p := range presets {
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		m := render(ctx, p, dry)
		if ctx.Err() != nil {
			return Failure(cancelled)
		}
		r.Measurements = append(r.Measurements, m)
		comparable = comparable || m.Code == "ok"
	}
	match(r.Measurements)
	if !comparable {
		r.Code = "no_comparable_audio"
	}
	return r
}

// Stage publishes only a completed evaluation. The stdio event loop calls
// this after it has accepted the result, never from a cancellable worker.
func (r *Result) Stage() {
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
