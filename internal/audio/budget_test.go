package audio

import (
	"bytes"
	"slices"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

// Keep wall-clock observations separate from benchmark means and driver stats.
func measureRoute(t *testing.T, label string, m *dsp.Mono, switching bool) {
	for _, n := range []int{64, 128, 256, 512} {
		r, err := newRoute(2, 0, n, m)
		if err != nil {
			t.Fatal(err)
		}
		in := bytes.Repeat(pcm(.1, 0), n)
		out := make([]byte, len(in))
		m.SetMuted(false)
		var times [500]time.Duration
		for i := range times {
			if switching {
				m.SetBypass(i%2 == 0)
			}
			start := time.Now()
			r.data(out, in, uint32(n))
			times[i] = time.Since(start)
		}
		if r.halted() {
			t.Fatal("route fault")
		}
		slices.Sort(times[:])
		t.Logf("%s n=%d p99=%v max=%v half-period=%v", label, n, times[494], times[499], time.Second*time.Duration(n)/96000)
	}
}
func TestNAMBudget(t *testing.T) {
	m, err := dsp.NewNAM(syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	measureRoute(t, "synthetic", m, false)
}
