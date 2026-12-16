package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

func TestTransitionBudget(t *testing.T) {
	b := fadeBudget{period: 100}
	for range 990 {
		if !b.accept(50) {
			t.Fatal("half period")
		}
	}
	for range 10 {
		if !b.accept(100) {
			t.Fatal("p99 boundary")
		}
	}
	if b.accept(51) {
		t.Fatal("p99 over budget")
	}
	b.slow = 0
	if b.accept(101) {
		t.Fatal("missed deadline")
	}
}

func TestTransitionUnevaluated(t *testing.T) {
	spec := testRig(t, 1, 1)
	p := config.Preset{Rig: &spec}
	ready, err := library.Prepare(p)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := newRoute(2, 0, 128, prepared(t, spec))
	r.active.Load().SetMuted(false)
	if r.evaluate(t.Context(), p, ready) != nil {
		t.Fatal("unhashed input")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if r.evaluate(ctx, ready.Preset, ready) != nil {
		t.Fatal("cancelled")
	}
	ready.Preset.Rig.Blocks[0].SHA256 = "bad"
	if r.evaluate(t.Context(), ready.Preset, ready) != nil || r.pending.Load() != nil || !ready.Mono.Muted() {
		t.Fatal("stale files")
	}
}

func TestTransitionMix(t *testing.T) {
	for _, gain := range []float32{1, -1} {
		spec := testRig(t, 1, gain)
		spec.Blocks = spec.Blocks[1:]
		r, _ := newBypassRoute(1, 0, 512)
		old := r.active.Load()
		old.SetMuted(false)
		old.ToggleTuner()
		old.ToggleTuner()
		next := prepared(t, spec)
		poll := r.startFade(t.Context(), old, next)
		if poll == nil || r.startFade(t.Context(), old, &dsp.Mono{}) != nil {
			t.Fatal("admission")
		}
		r.pending.Load().deadline = time.Second
		in, out := bytes.Repeat(pcm(.25), 512), make([]byte, 512*8)
		for block := range 2 {
			r.data(out, in, 512)
			for i := range 512 {
				pos := min(960, 512*block+i+1)
				want := float32(.25 * (1 + (float64(gain)-1)*float64(pos)/960))
				left, right := binary.NativeEndian.Uint32(out[i*8:]), binary.NativeEndian.Uint32(out[i*8+4:])
				if left != right || math.Float32frombits(left) != want {
					t.Fatalf("block %d sample %d: %v want %v", block, i, math.Float32frombits(left), want)
				}
			}
			if done, applied := poll(); done != (block == 1) || applied != done {
				t.Fatal("ack", done, applied)
			}
		}
		if r.active.Load() != next || next.Generation() <= old.Generation() || r.pending.Load() != nil {
			t.Fatal("generation")
		}
		old.SetMuted(true)
		r.data(out, in, 512)
		if !bytes.Equal(out, bytes.Repeat(pcm(.25*gain, .25*gain), 512)) {
			t.Fatal("retired controls")
		}
	}
}

func TestTransitionFallback(t *testing.T) {
	for _, reason := range []string{"short", "overrun", "mute-old", "mute-new", "fault", "stop"} {
		t.Run(reason, func(t *testing.T) {
			r, _ := newBypassRoute(1, 0, 128)
			old := r.active.Load()
			old.SetMuted(false)
			next, err := dsp.NewNAM([]byte(doubleGainModel))
			if err != nil {
				t.Fatal(err)
			}
			poll := r.startFade(t.Context(), old, next)
			n, x := 128, float32(.25)
			switch reason {
			case "short":
				n--
			case "overrun":
				r.pending.Load().deadline = -1
			case "mute-old":
				old.SetMuted(true)
			case "mute-new":
				next.SetMuted(true)
			case "fault":
				x = math.MaxFloat32
			case "stop":
				r.stopped.Store(true)
			}
			out := bytes.Repeat([]byte{255}, n*8)
			r.data(out, bytes.Repeat(pcm(x), n), uint32(n))
			done, applied := poll()
			if !bytes.Equal(out, make([]byte, len(out))) || applied || r.active.Load() != old {
				t.Fatal("unsafe output")
			}
			if reason == "fault" && r.fault.Load() != faultInference {
				t.Fatal("fault not latched")
			}
			if !r.halted() && (!done || !old.Muted() || !next.Muted()) {
				t.Fatal("missing fallback")
			}
		})
	}
}

func TestTransitionAllocs(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 128)
	r.active.Load().SetMuted(false)
	next := &dsp.Mono{}
	next.SetMuted(false)
	c := r.candidate(next)
	c.deadline = time.Second
	r.pending.Store(c)
	in, out := bytes.Repeat(pcm(.25), 128), make([]byte, 128*8)
	if n := testing.AllocsPerRun(100, func() { c.pos = 0; r.data(out, in, 128) }); n != 0 || c.pos != 128 {
		t.Fatal(n, c.pos)
	}
}

// Admission is host-dependent. Report actual decisions without making
// CI success depend on the load of the machine running the tests.
func BenchmarkTransitionAdmission(b *testing.B) {
	for _, tc := range overlapCases {
		b.Run(tc.name, func(b *testing.B) {
			spec := tc.rig(b)
			preset, err := library.Pin(config.Preset{Rig: &spec})
			if err != nil {
				b.Fatal(err)
			}
			r, err := newRoute(2, 0, 128, prepared(b, spec))
			if err != nil {
				b.Fatal(err)
			}
			count := 0
			for b.Loop() {
				if r.withinBudget(b.Context(), preset, preset) {
					count++
				}
			}
			b.ReportMetric(float64(count), "admitted")
		})
	}
}
