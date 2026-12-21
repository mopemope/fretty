package audio

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/dsp"
)

func BenchmarkPitch(b *testing.B) {
	spec := testRig(b, 256, .5)
	for _, semi := range []int{0, -1, -2, 24} {
		spec.Pitch = dsp.Pitch{Semitones: semi, Mix: 1}
		for _, n := range []int{64, 128, 256, 512} {
			for _, dual := range []bool{false, true} {
				b.Run(fmt.Sprintf("%d/%d/dual=%t", semi, n, dual), func(b *testing.B) { benchmarkOverlap(b, spec, n, dual) })
			}
		}
	}
}

func TestPitchMute(t *testing.T) {
	spec := mergeRig(t)
	spec.Pitch = dsp.Pitch{Semitones: 12, Mix: 1}
	m := prepared(t, spec)
	m.SetMuted(false)
	l, r := make([]float32, 8192), make([]float32, 8192)
	l[0] = 1
	if ok, _ := m.ProcessStereoGeneration(l[:1], r[:1], l[:1], m.Generation()); !ok {
		t.Fatal("input")
	}
	m.SetMuted(true)
	if ok, _ := m.ProcessStereoGeneration(l[:1], r[:1], l[:1], m.Generation()); !ok {
		t.Fatal("mute")
	}
	m.SetMuted(false)
	if ok, _ := m.ProcessStereoGeneration(l, r, l, m.Generation()); !ok {
		t.Fatal("resume")
	}
	for i := range l {
		if l[i] != 0 || r[i] != 0 {
			t.Fatal("stale grain", i)
		}
	}
}

// At +12 the new wet signal starts later than the 20 ms crossfade.
// A constant input must not fall silent as the new history fills.
func TestPitchFade(t *testing.T) {
	spec := testRig(t, 1, 1)
	spec.Blocks = spec.Blocks[1:]
	spec.Pitch = dsp.Pitch{Semitones: 12, Mix: 1}
	for _, delay := range []int{0, 4800} {
		if delay != 0 {
			spec.Blocks[0].Branch = "left"
			right := spec.Blocks[0]
			right.ID, right.Branch = "right", "right"
			spec.Blocks = append(spec.Blocks, right)
			spec.Mixer = &dsp.Mixer{Left: dsp.Lane{Pan: -100, DelaySamples: delay}, Right: dsp.Lane{Pan: 100, DelaySamples: delay}}
		}
		testPitchFade(t, spec)
	}
}

func testPitchFade(t *testing.T, spec dsp.Rig) {
	t.Helper()
	next := prepared(t, spec)
	r, err := newBypassRoute(1, 0, 128)
	if err != nil {
		t.Fatal(err)
	}
	r.active.Load().SetMuted(false)
	poll := r.startFade(t.Context(), r.active.Load(), next)
	if poll == nil {
		t.Fatal("start")
	}
	r.pending.Load().deadline = time.Second
	in, out := bytes.Repeat(pcm(.25), 128), make([]byte, 128*8)
	for block := range 128 {
		r.data(out, in, 128)
		for i := 0; i < len(out); i += 4 {
			x := math.Float32frombits(binary.NativeEndian.Uint32(out[i:]))
			if !(x > .249 && x < .251) {
				t.Fatalf("frame=%d value=%g", 128*block+i/8, x)
			}
		}
		if done, applied := poll(); done {
			if !applied || block != (next.WarmupSamples()+overlapSamples-1)/128 {
				t.Fatal("aborted")
			}
			return
		}
	}
	t.Fatal("fade did not finish")
}

// Continuous input across block boundaries exercises chord tracking.
// Precompute the signal outside the timed loop.
func BenchmarkPitchChord(b *testing.B) {
	benchmarkPitchVoicing(b, []float64{110, 138.5, 165})
}

// Open G at half-Hz spacing exercises independent partial tracking.
func BenchmarkPitchOpenG(b *testing.B) {
	benchmarkPitchVoicing(b, []float64{98, 123.5, 147, 196, 247, 392})
}

func benchmarkPitchVoicing(b *testing.B, notes []float64) {
	spec := testRig(b, 256, .5)
	for _, semi := range []int{0, -1, -2} {
		spec.Pitch = dsp.Pitch{Semitones: semi, Mix: 1}
		for _, n := range []int{64, 128, 256, 512} {
			for _, dual := range []bool{false, true} {
				b.Run(fmt.Sprintf("%d/%d/dual=%t", semi, n, dual), func(b *testing.B) {
					o := overlapFixture(b, prepared(b, spec), prepared(b, spec), n)
					// Loop two seconds at half-Hz spacing to avoid discontinuities.
					in := make([]byte, 96000*8)
					for i := range 96000 {
						var v float64
						for _, hz := range notes {
							for h := 1; h <= 6; h++ {
								v += .1 / float64(h) * math.Sin(2*math.Pi*hz*float64(h*i)/48000)
							}
						}
						binary.NativeEndian.PutUint32(in[i*8:], math.Float32bits(float32(v)))
					}
					pos := 0
					run := func() bool {
						filled := copy(o.in, in[pos:])
						pos += filled
						if pos == len(in) {
							pos = copy(o.in[filled:], in)
						}
						if dual {
							return o.process(n)
						}
						ok, muted := o.a.process(o.out, o.in, uint32(n))
						return ok && !muted
					}
					for range 48000 / n {
						if !run() {
							b.Fatal("prime")
						}
					}
					reportOverlap(b, n, measureBlocks(b, run))
				})
			}
		}
	}
}
