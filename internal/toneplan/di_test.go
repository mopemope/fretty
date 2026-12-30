package toneplan

import (
	"math"
	"testing"
)

func steppedDI() []float32 {
	x := make([]float32, 20*diWindow)
	for i := range x {
		x[i] = .01
		if i >= len(x)/2 {
			x[i] = .1
		}
		if i%100 < 50 {
			x[i] *= -1
		}
	}
	return x
}

func TestDIAnalysis(t *testing.T) {
	x := steppedDI()
	a, windows := analyzeDI(x)
	if a.Crest == nil || a.Contrast == nil || math.Abs(*a.Contrast-20) > 1e-5 || a.Active != 1 || len(windows.soft) != 5 {
		t.Fatal(a)
	}
	if b, _ := analyzeDI(x[:len(x)/2]); b.Contrast != nil {
		t.Fatal(b)
	}
	if b, _ := analyzeDI(x[:100]); b.Contrast != nil || b.Input.Silent {
		t.Fatal(b)
	}
	x[0] = 1
	if b, _ := analyzeDI(x); b.Input.Clips != 1 {
		t.Fatal(b)
	}
	clear(x)
	if b, _ := analyzeDI(x); b.Active != 0 || !b.Input.Silent {
		t.Fatal(b)
	}
}

func TestDICompare(t *testing.T) {
	_, c, p := fixture(t)
	dry := steppedDI()
	_, w := analyzeDI(dry)
	q := diRequest{ID: "ABCDEFGHIJKLMNOPQRSTUVWXYZ", Mode: "amp", Plans: []PlanSpec{p, p}}
	if !q.valid() {
		t.Fatal("flat plans")
	}
	r := q.compare(t.Context(), &Resolver{Catalog: c}, dry, w, Result{Code: "ok"})
	if r.Code != "ok" || r.Count != 2 || r.Measurements[1].Relative == nil || *r.Measurements[1].Relative.Low != 0 || r.Measurements[0].Contrast == nil || len(r.Measurements[0].Sections) != 0 {
		t.Fatal(r)
	}
	q.Plans[1].Bass = -1
	if q.valid() {
		t.Fatal("non-flat amp")
	}
	q.Mode = "settings"
	if !q.valid() {
		t.Fatal("same assets")
	}
	q.Plans[1].Amp.ID = "other"
	if q.valid() {
		t.Fatal("mixed assets")
	}
	q.Mode = "amp"
	q.Plans[1].Bass = 0
	q.Plans[1].Cab = &Ref{}
	if q.valid() {
		t.Fatal("mixed cabs")
	}
	m, a := measureTake(stereo{dry, dry}, w)
	for i := range dry {
		dry[i] *= 2
	}
	n, b := measureTake(stereo{dry, dry}, w)
	d := relativeEnergy(n.level(), m.level(), b, a, 1)
	if math.Abs(*d.Low) > 1e-8 || math.Abs(*d.High) > 1e-8 || math.Abs(*d.Mid) > 1e-8 {
		t.Fatal(d)
	}
	clear(dry[:len(dry)/2])
	m, _ = measureTake(stereo{dry, dry}, w)
	if !m.WindowLost || m.Contrast != nil {
		t.Fatal(m)
	}
	dry[0] = 1
	m, _ = measureTake(stereo{dry, dry}, w)
	if m.Code != "clipped" {
		t.Fatal(m)
	}
}
