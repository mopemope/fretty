package toneplan

import (
	"math"
	"testing"
)

func TestMatch(t *testing.T) {
	_, c, base := fixture(t)
	base.Version = 3
	base.GateDB = -90
	target := base
	target.Bass = 3
	run := func(p PlanSpec, dry []float32) Result {
		return (matchRequest{Base: base, Target: p}).search(t.Context(), c, dry, diWindows{}, Result{Version: 1, Code: "ok"})
	}
	r := run(target, evaluationRiff())
	if r.Code != "ok" || r.Match == nil || r.Count != 2 || r.PlanResult == nil {
		t.Fatal(r)
	}
	m := r.Match
	t.Logf("before %+v after %+v", m.Before, m.After)
	if m.Before.Distance <= 0 || m.After.Distance != 0 || m.Renders > 18 {
		t.Fatal(m)
	}
	plans := r.PlanResult.Plans
	if len(plans) != 2 || plans[0].Bass != 0 || plans[1].Bass != 3 || plans[1].GateDB != -90 || !plans[1].sameAssets(base) || !validComparison(plans) {
		t.Fatal(plans)
	}
	drive := base
	drive.Gain = 3
	fit := run(drive, evaluationRiff())
	if fit.Count != 2 || fit.Match.After.Distance >= fit.Match.Before.Distance || fit.PlanResult.Plans[1].Gain <= 0 {
		t.Fatalf("gain match %+v %+v", fit.Match, fit.PlanResult)
	}
	same := run(base, evaluationRiff())
	if same.Count != 1 || same.Match.Renders != 2 || same.Match.After.Distance != 0 {
		t.Fatal(same)
	}
	if silent := run(target, make([]float32, 4800)); silent.Code != "no_comparable_audio" || silent.PlanResult != nil {
		t.Fatal(silent)
	}
	conflict := target
	conflict.Amp.Role = "amp_head"
	conflict.Cab = &Ref{Role: "cab"}
	if bad := run(conflict, evaluationRiff()); bad.Code != Unknown.Error() || bad.PlanResult != nil {
		t.Fatal(bad)
	}
	conflict.Amp.ID = downloadPrefix + conflict.Amp.ID
	if bad := run(conflict, evaluationRiff()); bad.Code != Invalid.Error() {
		t.Fatal(bad)
	}
	target.Amp.SHA = "stale"
	if bad := run(target, evaluationRiff()); bad.Code == "ok" || bad.PlanResult != nil {
		t.Fatal(bad)
	}
}

func TestMatchIgnoresLevel(t *testing.T) {
	// Binary scaling preserves each sample ratio exactly. Only float64 log rounding remains.
	x := evaluationRiff()
	y := make([]float32, len(x))
	for i, v := range x {
		y[i] = v / 2
	}
	a, b := matchSignal{}, matchSignal{}
	a.m, a.bands = measureTake(stereo{x, x}, diWindows{})
	b.m, b.bands = measureTake(stereo{y, y}, diWindows{})
	d, ok := a.delta(b)
	if !ok || d.Distance > 1e-10 || math.Abs(d.RMS-20*math.Log10(2)) > 1e-10 {
		t.Fatal(d)
	}
	unsafe := a
	unsafe.m.TruePeak = 1
	if _, ok := unsafe.delta(b); ok {
		t.Error("accepted intersample overload")
	}
	unsafe = a
	unsafe.m.WindowLost = true
	if _, ok := b.delta(unsafe); ok {
		t.Error("accepted lost windows")
	}
	unsafe = a
	unsafe.m.Code = "clipped"
	if _, ok := unsafe.delta(b); ok {
		t.Error("accepted clipped audio")
	}
}
