package toneplan

import (
	"cmp"
	"context"
	"math"
	"slices"

	"github.com/mopemope/fretty/internal/recording"
)

type DIReport struct {
	TruePeak float64  `json:"true_peak"`
	Source   string   `json:"source"`
	ID       string   `json:"selection_id"`
	Seconds  float64  `json:"seconds"`
	Input    Channel  `json:"input"`
	Active   float64  `json:"active_fraction"`
	Crest    *float64 `json:"crest_db,omitempty"`
	Contrast *float64 `json:"contrast_db,omitempty"`
}

func crestDB(peak, rms float64) *float64 {
	if rms <= 0 || peak <= 0 {
		return nil
	}
	return new(20 * math.Log10(peak/rms))
}

const diWindow = recording.Rate / 10

type diWindows struct{ soft, hard []int }

// Compute energy in the same input-selected windows for every render.
// Subtract DC per window and combine channels without phase cancellation.
func windowLevel(channels [][]float32, starts []int) float64 {
	var power float64
	for _, x := range channels {
		for _, i := range starts {
			_, rms, _ := centered(x[i : i+diWindow])
			power += rms * rms
		}
	}
	return math.Sqrt(power / float64(len(channels)*len(starts)))
}

func (w diWindows) contrast(channels ...[]float32) (*float64, bool) {
	if len(w.soft) == 0 {
		return nil, false
	}
	soft, hard := windowLevel(channels, w.soft), windowLevel(channels, w.hard)
	if soft == 0 || hard == 0 {
		return nil, true
	}
	return new(20 * math.Log10(hard/soft)), false
}

func analyzeDI(x []float32) (*DIReport, diWindows) {
	var stats channelStats
	for _, v := range x {
		stats.add(v)
	}
	a := &DIReport{TruePeak: monoTruePeak(x), Source: "selected_di", Seconds: float64(len(x)) / recording.Rate, Input: stats.result(len(x))}
	a.Crest = crestDB(a.Input.Peak, a.Input.RMS)
	type window struct {
		start int
		level float64
	}
	var windows []window
	var peak float64
	for i := 0; i < len(x); i += diWindow {
		_, level, _ := centered(x[i:min(i+diWindow, len(x))])
		peak = max(peak, level)
		windows = append(windows, window{i, level})
	}
	floor := max(peak*.01, math.Pow(10, -70.0/20))
	windows = slices.DeleteFunc(windows, func(w window) bool {
		if w.level <= floor {
			return true
		}
		a.Active += float64(min(diWindow, len(x)-w.start))
		return w.start+diWindow > len(x)
	})
	a.Active /= float64(len(x))
	n := len(windows) / 4
	if n < 5 {
		return a, diWindows{}
	}
	slices.SortStableFunc(windows, func(a, b window) int { return cmp.Compare(a.level, b.level) })
	var w diWindows
	for i := range n {
		w.soft = append(w.soft, windows[i].start)
		w.hard = append(w.hard, windows[len(windows)-1-i].start)
	}
	d, _ := w.contrast(x)
	if d == nil || *d < 6 {
		return a, diWindows{}
	}
	a.Contrast = d
	return a, w
}

func diError(err error) Result {
	r := Result{Version: 1, Code: "di_changed", Hints: []string{"Select one take locally with fretty recording select-di, then analyze again."}}
	if err == recording.DINone || err == recording.DIExpired {
		r.Code = err.Error()
	}
	return r
}

// ExecuteDI is deliberately separate from Execute, which the CLI also
// dispatches by operation name without the MCP session's DI permission.
func ExecuteDI(ctx context.Context, op string, data []byte) Result {
	var q diRequest
	var feedback struct {
		feedbackRequest
		ID *string `json:"selection_id"`
	}
	var selected struct {
		matchRequest
		ID string `json:"selection_id"`
	}
	switch op {
	case "feedback":
		if Decode(data, &feedback) != nil || !feedback.valid() {
			return InvalidRequest(op)
		}
		if feedback.ID == nil {
			// Permission alone never selects a take.
			return Execute(ctx, op, data)
		}
		if !recording.ValidSelectionID(*feedback.ID) {
			return InvalidRequest(op)
		}
		q.ID = *feedback.ID
		q.RenderSettings = feedback.RenderSettings
	case "di_analyze":
		if Decode(data, &struct{}{}) != nil {
			return InvalidRequest(op)
		}
	case "di_match":
		if Decode(data, &selected) != nil || !selected.validFit(selected.FitAmp) || !recording.ValidSelectionID(selected.ID) || selected.Base.Version == 0 || selected.Target.Version == 0 {
			return InvalidRequest(op)
		}
		q.ID = selected.ID
	case "di_evaluate":
		if Decode(data, &q) != nil || !q.valid() {
			return InvalidRequest(op)
		}
	default:
		return InvalidRequest(op)
	}
	return withSelectedDI(ctx, q.ID, func(dry []float32, windows diWindows, r Result) Result {
		switch op {
		case "feedback":
			return feedback.run(func(plans []PlanSpec) Result {
				q.Mode, q.Plans, q.feedback = "settings", plans, true
				if !q.valid() {
					return InvalidRequest(op)
				}
				return q.evaluate(ctx, dry, windows, r)
			})
		case "di_match":
			return selected.run(ctx, dry, windows, r)
		case "di_evaluate":
			return q.evaluate(ctx, dry, windows, r)
		}
		return r
	})
}

func withSelectedDI(ctx context.Context, selection string, compare func([]float32, diWindows, Result) Result) Result {
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	id, dry, err := recording.SelectedDI(selection)
	if err != nil {
		return diError(err)
	}
	a, windows := analyzeDI(dry)
	a.ID = id
	r := Result{Version: 1, Code: "ok", DI: a}
	switch {
	case a.TruePeak >= 1:
		r.Code = "di_clipped"
		r.Hints = []string{"Input true peak reached full scale. Record again at a lower level."}
	case a.Active == 0:
		r.Code = "no_comparable_audio"
		r.Hints = []string{"Record again with an audible signal."}
	case a.Contrast == nil:
		r.Hints = []string{"Contrast unavailable. Try at least two seconds of contrasting quiet and loud playing."}
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	if r.Code == "ok" {
		r = compare(dry, windows, r)
	}
	if ctx.Err() != nil {
		return Failure(cancelled)
	}
	return r
}

// CheckDI is called at delivery, after any queued protocol traffic.
func (r Result) CheckDI() Result {
	if r.DI == nil {
		return r
	}
	if _, _, err := recording.SelectedDI(r.DI.ID); err != nil {
		return diError(err)
	}
	return r
}
