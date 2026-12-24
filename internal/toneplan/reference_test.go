package toneplan

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
)

func referenceFile(t *testing.T, x []float32) string {
	t.Helper()
	f, err := recording.NewDI()
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 0, len(x)*4)
	for _, v := range x {
		buf = binary.NativeEndian.AppendUint32(buf, math.Float32bits(v))
	}
	if err := f.WriteBlock(buf); err != nil {
		t.Fatal(err)
	}
	path, err := f.Finish(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReferenceMatch(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	_, c, base := fixture(t)
	target := base
	target.Bass = 3
	_, p := (&Resolver{Catalog: c}).resolvePlans(t.Context(), []PlanSpec{target})
	ready, err := library.Prepare(p[0])
	if err != nil {
		t.Fatal(err)
	}
	ready.Mono.SetMuted(false)
	dry := evaluationRiff()
	wet, err := alignedRender(t.Context(), ready.Mono, dry)
	if err != nil {
		t.Fatal(err)
	}
	path := referenceFile(t, wet[0])
	invalid := make([]float32, len(dry))
	for _, v := range []float32{0, .1, 1} {
		for i := range invalid {
			invalid[i] = v
		}
		if v == 1 {
			invalid[0] = 0
		}
		if _, err := LoadReference(referenceFile(t, invalid), ""); err == nil {
			t.Fatal("accepted silence, DC or clipping", v)
		}
	}
	// A shorter paired take makes a fallback to the synthetic phrase detectable.
	paired := dry[:len(dry)/2]
	for _, pair := range []struct{ target, input, mode string }{
		{path, "", "synthetic"},
		{referenceFile(t, wet[0][:len(paired)]), referenceFile(t, paired), "paired_di"},
	} {
		ref, err := LoadReference(pair.target, pair.input)
		if err != nil {
			t.Fatal(err)
		}
		r := ref.search(t.Context(), c, base)
		// Float32 round-trip and deterministic preparation must recover the exact target.
		if r.Count != 2 || r.Match == nil || r.Match.Reference.Input != pair.mode || r.Match.After.Distance != 0 || r.Match.Renders > 17 || r.PlanResult.Plans[1].Bass != 3 {
			t.Fatal(r, r.Match)
		}
	}
	// Sample peaks of .8 hide an intersample peak above full scale.
	for i := range invalid {
		invalid[i] = .8
		if i%4 >= 2 {
			invalid[i] = -.8
		}
	}
	for _, x := range [][]float32{invalid, make([]float32, len(dry)), dry[:len(dry)-1]} {
		if _, err := LoadReference(path, referenceFile(t, x)); err == nil {
			t.Fatal("accepted overloaded, silent or mismatched DI")
		}
	}
}

func TestReferenceDuration(t *testing.T) {
	// Repeating a block padded with silence must not change the score.
	// Float64 accumulation over two passes permits tiny rounding error.
	x := make([]float32, 48000)
	copy(x, evaluationRiff()[:24000])
	y := append(append([]float32{}, x...), x...)
	a, b := matchSignal{}, matchSignal{}
	a.m, a.bands = measureTake(stereo{x, x}, diWindows{})
	b.m, b.bands = measureTake(stereo{y, y}, diWindows{})
	b.scaleDuration(len(x), len(y))
	d, ok := a.delta(b)
	if !ok || d.Distance > 1e-9 {
		t.Fatal(d)
	}
}
