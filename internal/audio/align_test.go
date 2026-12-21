package audio

import (
	"encoding/binary"
	"fmt"
	"github.com/mopemope/fretty.go/internal/dsp"
	"os"
	"testing"
)

// Synthetic NAM before and after the split, with a 17-sample R offset.
func alignedRig(t testing.TB) dsp.Rig {
	t.Helper()
	rig := splitRig(t)
	file := rig.Blocks[3].File
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(data[44+17*4:], binary.LittleEndian.Uint32(data[44:]))
	clear(data[44:48])
	if err := os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	post := rig.Blocks[0]
	post.ID, post.Branch = "post", "post"
	rig.Blocks = append(rig.Blocks, post)
	rig.Mixer = &dsp.Mixer{AutoAlign: true, Spread: 35, Left: dsp.Lane{Pan: -100}, Right: dsp.Lane{Pan: 100, Invert: true}}
	return rig
}

func TestAlignBranches(t *testing.T) {
	rig := alignedRig(t)
	m := prepared(t, rig)
	if l, r := m.Alignment(); l != 17 || r != 0 || !m.Muted() {
		t.Fatal(l, r)
	}
	if got := m.WarmupSamples(); got != 17 {
		t.Fatalf("auto-aligned fade warmup = %d, want 17", got)
	}
	rig.Mixer.Left.Solo = true
	if l, r := prepared(t, rig).Alignment(); l != 0 || r != 0 {
		t.Fatal(l, r)
	}
}

// Auto alignment runs during preparation, before the first audio block.
func BenchmarkAlignPrepare(b *testing.B) {
	spec := alignedRig(b)
	b.ReportAllocs()
	for b.Loop() {
		m := prepared(b, spec)
		if l, r := m.Alignment(); l != 17 || r != 0 {
			b.Fatal(l, r)
		}
	}
}

func BenchmarkAlign(b *testing.B) {
	spec := alignedRig(b)
	for _, n := range []int{64, 128, 256, 512} {
		for _, dual := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/dual=%t", n, dual), func(b *testing.B) { benchmarkOverlap(b, spec, n, dual) })
		}
	}
}
