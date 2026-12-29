package toneplan

import (
	"encoding/json/v2"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
)

func TestProposalOverload(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	_, c, flat := fixture(t)
	hot := flat
	hot.Version, hot.Bass, hot.Middle, hot.Treble = 3, 6, 6, 6
	r := Evaluate(c, []PlanSpec{hot, flat}, true)
	if r.Code != "ok" || r.Batch == "" || len(r.Measurements) != 2 {
		t.Fatal(r)
	}
	a, b := r.Measurements[0], r.Measurements[1]
	if a.Left.Clips == 0 || a.TruePeak < 1 || a.Code != "clipped" || a.Slot != 0 || a.Trim != nil || b.Relative != nil || b.Slot != 1 || len(r.Hints) == 0 {
		t.Fatal(a, b)
	}
	if q, err := Batches(); err != nil || len(q) != 1 || len(q[0].Plans) != 1 || q[0].Plans[0].Version != 1 {
		t.Fatal(q, err)
	}
	if mixed := Evaluate(c, []PlanSpec{flat, hot}, false); mixed.Measurements[1].Relative != nil || mixed.Measurements[1].Trim != nil {
		t.Fatal("clipped candidate was compared")
	}
	if bad := Evaluate(c, []PlanSpec{hot}, true); bad.Code != "no_comparable_audio" || bad.Batch != "" || LatestBatchID() != r.Batch {
		t.Fatal(bad)
	}
}

func TestIntersampleProposal(t *testing.T) {
	x := make([]float32, 4800)
	for i := range x {
		x[i] = .8
		if i%4 >= 2 {
			x[i] = -.8
		}
	}
	di, _ := analyzeDI(x)
	m, _ := measureTake(stereo{x, x}, diWindows{})
	if di.TruePeak != m.TruePeak || di.Input.Clips != 0 {
		t.Fatal(di)
	}
	if m.TruePeak <= 1 || m.Left.Clips != 0 || m.Code != "clipped" {
		t.Fatal(m)
	}
	m.Code = "ok"
	m.checkPeak()
	if m.Code != "clipped" {
		t.Fatal("intersample overload missing from proposal")
	}
}

func TestFeedbackIdentical(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	base.Version = 4
	base.FX = &Effects{FX: dsp.FX{Compressor: dsp.Compressor{Enabled: true, Threshold: -6, Ratio: 4, Attack: 10, Release: 150}}}
	r := feedbackFromPlan(t, base, "too_compressed")
	if r.Code != "no_measurable_change" || r.PlanResult != nil || len(r.Hints) == 0 || len(r.Measurements) != 1 || r.Count != 1 {
		t.Fatal(r.Code, r.Count, r.Hints)
	}
}

func TestGuideTraits(t *testing.T) {
	dir, _, base := fixture(t)
	guideModelDir(t, dir)
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	amp, _ := json.Marshal(base.Amp)
	req := fmt.Appendf(nil, `{"amp":%s,"target":{"artist":"Example","style":"metal","treble":"smooth","middle":"forward"}}`, amp)
	g := Guide(t.Context(), req)
	if g.GuideResult == nil || g.Status != "ready" || g.PlanResult == nil || len(g.Measurements) != 3 {
		t.Fatal(g)
	}
	plans := g.PlanResult.Plans
	if plans[0].Version != 1 || plans[1].Version != 3 || plans[1].Style != "" || plans[1].Gain <= 0 || plans[1].Treble >= 0 || plans[1].Middle <= 0 || plans[1].Bass >= 0 {
		t.Fatal(plans)
	}
	data, _ := json.Marshal(g.PlanResult)
	if strings.Contains(string(data), "Example") {
		t.Fatal(string(data))
	}
	ev := Execute(t.Context(), "evaluate", data)
	prep := Execute(t.Context(), "prepare", req)
	if ev.Code != "ok" || prep.Code != "ok" || !reflect.DeepEqual(ev.Plans, plans) || !reflect.DeepEqual(prep.Plans, plans) || LatestBatchID() != "" {
		t.Fatal(ev.Code, prep.Code)
	}
	want := TargetCheck{Bass: "aligned", Middle: "aligned", Treble: "aligned"}
	if g.Measurements[0].TargetCheck != nil || !reflect.DeepEqual(g.Measurements[2].TargetCheck, &want) || !reflect.DeepEqual(g.Measurements, prep.Measurements) {
		t.Fatal(g.Measurements)
	}
	if d := ev.Measurements[2].Relative; d == nil || d.Reference != 1 || *d.High >= 0 || *d.Mid <= 0 || *d.Low >= 0 {
		t.Fatal(d)
	}
	for _, bad := range []string{`"style":"jazz","target":{"style":"metal"}`, `"target":{"style":"metal","gain":"invalid"}`, `"target":{"style":"metal","artist":"/path"}`} {
		if x := Guide(t.Context(), fmt.Appendf(nil, `{"amp":%s,%s}`, amp, bad)); x.Code != "invalid_request" {
			t.Fatal(x)
		}
	}
}

func TestTargetControlsAndDirections(t *testing.T) {
	target := Target{Style: "metal", Gain: "clean", Bass: "balanced", Middle: "scooped", Treble: "bright"}
	target.defaults()
	for _, p := range target.variations(PlanSpec{Version: 1})[1:] {
		if p.Gain >= 0 || p.Bass != 0 || p.Middle >= 0 || p.Treble <= 0 {
			t.Fatal(p)
		}
	}
	if got := target.check(&ToneDelta{Mid: new(1.), High: new(0.)}); got == nil || got.Bass != "" || got.Middle != "opposite" || got.Treble != "unchanged" {
		t.Fatal(got)
	}
	if got := target.check(nil); got == nil || got.Middle != "unavailable" || got.Treble != "unavailable" {
		t.Fatal(got)
	}
}

func TestFeedbackPartialDuplicate(t *testing.T) {
	dir, c, base := fixture(t)
	guideModelDir(t, dir)
	base.Version = 4
	base.FX = &Effects{FX: dsp.FX{Compressor: dsp.Compressor{Enabled: true, Threshold: -8, Ratio: 4, Attack: 1, Release: 150}}}
	// Only the stronger reduction crosses the phrase's detector peak.
	r := feedbackFromPlan(t, base, "too_dynamic")
	if r.Count != 2 || r.PlanResult == nil || len(r.Feedback) != 1 || !reflect.DeepEqual(r.Feedback[0].After, []float32{-12}) || r.PlanResult.Plans[1].FX.Compressor.Threshold != -12 {
		t.Fatal(r.Code, r.Count, r.Feedback)
	}
	if ev := Evaluate(c, r.PlanResult.Plans, false); ev.Measurements[1].Left != r.Measurements[1].Left || ev.Measurements[1].IdenticalTo != 0 {
		t.Fatal(ev.Code)
	}
}
