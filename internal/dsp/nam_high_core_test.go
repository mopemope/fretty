package dsp

import "testing"

// PrepareHighProbe is linked into audio tests via -overlay only.
// The filter pair adds the same 48 frames per stage as Prepare2x.
func PrepareHighProbe(t testing.TB, r Rig, f int) *Mono {
	t.Helper()
	if f != 2 && f != 4 && f != 8 {
		t.Fatal("unsupported factor")
	}
	// Only this offline probe may request eight phases.
	m, err := new(RigBuilder).prepare(r, f)
	if err != nil {
		t.Fatal(err)
	}
	if m.OversampleFactor() != f {
		t.Fatal("missing NAM stage")
	}
	return m
}
