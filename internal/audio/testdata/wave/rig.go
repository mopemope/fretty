package dsp

import (
	"testing"

	"github.com/meteuix/vst3go/v2/pkg/dsp/nam"
)

// Overlay only. Force the baseline to use the pinned Go processors,
// retaining production filters and delay state.
func InstallWaveProbe(t testing.TB, m *Mono, load func() *nam.Model) {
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
