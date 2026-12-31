package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/mopemope/fretty/internal/dsp"
)

func roomRig(t testing.TB, n int, last float32) dsp.Rig {
	t.Helper()
	rig := mergeRig(t)
	b := testIRRig(t, n, []float32{.5, -1}).Blocks[1]
	b.Branch, b.Role = "post", "room"
	w, err := os.ReadFile(b.File)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(w[len(w)-8:], math.Float32bits(.25))
	binary.LittleEndian.PutUint32(w[len(w)-4:], math.Float32bits(last))
	if err := os.WriteFile(b.File, w, 0600); err != nil {
		t.Fatal(err)
	}
	rig.Blocks = append(rig.Blocks, b)
	return rig
}

func TestRoomTail(t *testing.T) {
	const n = 96000
	rig := roomRig(t, n, 1)
	m := prepared(t, rig)
	m.SetMuted(false)
	l, r := make([]float32, n+512), make([]float32, n+512)
	l[0] = .5
	if ok, _ := m.ProcessStereoGeneration(l, r, l, m.Generation()); !ok {
		t.Fatal("process")
	}
	for i := range l {
		var a, b float32
		switch i {
		case 0:
			a, b = .25, .25
		case n - 1:
			a, b = .125, -.25
		}
		if !(math.Abs(float64(l[i]-a)) < 1e-6 && math.Abs(float64(r[i]-b)) < 1e-6) {
			t.Fatal(i, l[i], r[i])
		}
	}
	if a := testing.AllocsPerRun(100, func() { m.ProcessStereoGeneration(l[:128], r[:128], l[:128], m.Generation()) }); a != 0 {
		t.Fatal(a)
	}
}

func TestRoomMutedTail(t *testing.T) {
	const n = 96000
	m := prepared(t, roomRig(t, n, 1))
	m.SetMuted(false)
	l, r := make([]float32, n+1024), make([]float32, n+1024)
	l[0] = .5
	if ok, muted := m.ProcessStereoGeneration(l[:1729], r[:1729], l[:1729], m.Generation()); !ok || muted {
		t.Fatal("input")
	}
	for _, mute := range []bool{true, false} {
		m.SetMuted(mute)
		clear(l)
		clear(r)
		end := len(l)
		if mute {
			end = 17
		}
		if ok, muted := m.ProcessStereoGeneration(l[:end], r[:end], l[:end], m.Generation()); !ok || muted != mute || slices.ContainsFunc(l, nonzero) || slices.ContainsFunc(r, nonzero) {
			t.Fatal("stale room output", mute)
		}
	}
}

func TestRoomFault(t *testing.T) {
	m := prepared(t, roomRig(t, 4097, math.MaxFloat32))
	m.SetMuted(false)
	l, r := make([]float32, 4352), make([]float32, 4352)
	l[0] = 8
	for range 2 {
		if ok, _ := m.ProcessStereoGeneration(l, r, l, m.Generation()); ok || slices.ContainsFunc(l, nonzero) || slices.ContainsFunc(r, nonzero) {
			t.Fatal("fault")
		}
	}
}

func TestRoomLimits(t *testing.T) {
	rig := roomRig(t, 96001, 1)
	if _, err := rig.Prepare(); err == nil {
		t.Fatal("duration")
	}
	rig = roomRig(t, 96000, 1)
	rig.Blocks[2].Role = "reverb"
	if _, err := rig.Prepare(); err != nil {
		t.Fatal(err)
	}
	other := rig.Blocks[2]
	other.ID = "extra"
	rig.Blocks = append(rig.Blocks, other)
	if _, err := rig.Prepare(); err == nil {
		t.Fatal("memory")
	}
	rig.Blocks = rig.Blocks[:3]
	rig.Blocks[2].Role = "cab"
	if _, err := rig.Prepare(); err == nil {
		t.Fatal("cab")
	}
}

// Exercise both sides of the Cab cutoff with dense synthetic taps.
// A 64-frame block only pays for the FFT on alternate calls.
func BenchmarkCabBoundary(b *testing.B) {
	for _, n := range []int{383, 384, 385, 448, 511, 512} {
		for _, stereo := range []bool{false, true} {
			spec := overlapCase{taps: n, stereo: stereo}.rig(b)
			file := spec.Blocks[1].File
			data, err := os.ReadFile(file)
			if err != nil {
				b.Fatal(err)
			}
			for i := 0; i < (len(data)-44)/4; i++ {
				v := .02 * math.Cos(.17*float64(i)) * math.Exp(-3*float64(i)/float64(n))
				binary.LittleEndian.PutUint32(data[44+4*i:], math.Float32bits(float32(v)))
			}
			if err := os.WriteFile(file, data, 0600); err != nil {
				b.Fatal(err)
			}
			for _, size := range []int{64, 128} {
				b.Run(fmt.Sprintf("%d/%d/stereo=%t", n, size, stereo), func(b *testing.B) { benchmarkOverlap(b, spec, size, false) })
			}
		}
	}
}

func BenchmarkRoom(b *testing.B) {
	for _, tc := range []struct {
		role string
		n    int
	}{{"cab", 4096}, {"room", 4096}, {"room", 96000}} {
		rig := roomRig(b, tc.n, 1)
		rig.Blocks[2].Role = tc.role
		for _, n := range []int{64, 128, 256, 512} {
			for _, dual := range []bool{false, true} {
				b.Run(fmt.Sprintf("%s%d/%d/dual=%t", tc.role, tc.n, n, dual), func(b *testing.B) { benchmarkOverlap(b, rig, n, dual) })
			}
		}
	}
}

func TestRoomProbe(t *testing.T) {
	rig := roomRig(t, 4097, math.MaxFloat32)
	rig.Blocks[2].InDB, rig.Blocks[2].OutDB = 12, 12
	m := prepared(t, rig)
	m.SetMuted(false)
	if m.ProbeRig() {
		t.Fatal("missed delayed overflow on right channel")
	}
}

func BenchmarkRoomPhase(b *testing.B) {
	for _, n := range []int{4096, 96000} {
		rig := roomRig(b, n, 1)
		for _, dual := range []bool{false, true} {
			b.Run(fmt.Sprintf("%d/dual=%t", n, dual), func(b *testing.B) {
				// The 32 warmup blocks end on a 128-frame hop boundary.
				samples := measureOverlap(b, rig, 64, dual)
				for phase, name := range []string{"first", "fft"} {
					times := make([]time.Duration, 0, (len(samples)+1)/2)
					for i := phase; i < len(samples); i += 2 {
						times = append(times, samples[i])
					}
					if len(times) == 0 {
						continue
					}
					p99, peak, over := overlapStats(times, time.Second*64/48000)
					b.ReportMetric(float64(p99), "ns/p99-"+name)
					b.ReportMetric(float64(peak), "ns/max-"+name)
					b.ReportMetric(float64(over), "overruns-"+name)
				}
			})
		}
	}
}

func TestCabStereoTail(t *testing.T) {
	for _, n := range []int{384, 385, 511, 4096} {
		t.Run(fmt.Sprint(n), func(t *testing.T) { checkCabStereoTail(t, n) })
	}
}

func checkCabStereoTail(t *testing.T, n int) {
	rig := roomRig(t, n, 1)
	rig.Blocks[2].Role = "cab"
	m := prepared(t, rig)
	m.SetMuted(false)
	l, r := make([]float32, n+512), make([]float32, n+512)
	run := func(start, end int) {
		t.Helper()
		if ok, muted := m.ProcessStereoGeneration(l[start:end], r[start:end], l[start:end], m.Generation()); !ok || muted {
			t.Fatal(start, end)
		}
	}
	l[0] = .5
	run(0, 193)
	run(193, len(l))
	for i := range l {
		var a, b float32
		switch i {
		case 0:
			a, b = .25, .25
		case n - 1:
			a, b = .125, -.25
		}
		if !(math.Abs(float64(l[i]-a)) < 1e-6 && math.Abs(float64(r[i]-b)) < 1e-6) {
			t.Fatal(i, l[i], r[i])
		}
	}
	// Bypass after the midpoint sum, before the next FFT. Both pending
	// channels must stay silent after the stage is switched back on.
	clear(l)
	clear(r)
	l[0] = .5
	run(0, 193)
	edit := m.Settings()
	for _, bypass := range []bool{true, false} {
		edit.Blocks[2].Bypass = bypass
		if err := m.UpdateEffects(edit); err != nil {
			t.Fatal(err)
		}
		clear(l)
		clear(r)
		end := len(l)
		if bypass {
			end = 1
		}
		run(0, end)
		if slices.ContainsFunc(l, nonzero) || slices.ContainsFunc(r, nonzero) {
			t.Fatal("replayed tail", bypass)
		}
	}
	if a := testing.AllocsPerRun(100, func() { m.ProcessStereoGeneration(l[:128], r[:128], l[:128], m.Generation()) }); a != 0 {
		t.Fatal(a)
	}
}
