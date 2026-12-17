package dsp

import (
	"testing"

	probe "github.com/mopemope/fretty.go/internal/audio/testdata/wave/probe"
)

// Overlay only. Replace just the processors inside a freshly prepared
// synthetic two-NAM chain, retaining production filters and delay state.
func InstallWaveProbe(t testing.TB, m *Mono, load func() *probe.Model) {
	t.Helper()
	for i := range 2 {
		s := &m.chain.stages[i]
		if d, ok := s.model.(*doubleNAM); ok {
			d.even, d.odd = load(), load()
		} else if s.model != nil {
			s.model = load()
		} else {
			t.Fatal("expected two leading NAM stages")
		}
	}
}
