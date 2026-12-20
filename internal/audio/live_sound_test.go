package audio

import (
	"bytes"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

func BenchmarkLiveNAM(b *testing.B) {
	for _, mode := range []string{"1x", "2x", "2x-room"} {
		b.Run(mode, func(b *testing.B) {
			spec := testRig(b, 1, 1)
			m := prepared(b, spec)
			if mode != "1x" {
				var err error
				m, err = spec.Prepare2x()
				if err != nil {
					b.Fatal(err)
				}
			}
			r, err := newRoute(2, 0, 256, m)
			if err != nil {
				b.Fatal(err)
			}
			if mode == "2x-room" {
				r.configure(config.Audio{RoomPercent: 8})
			}
			m.SetMuted(false)
			in, out := make([]byte, 2048), make([]byte, 2048)
			copy(in, pcm(.2))
			b.ReportAllocs()
			for b.Loop() {
				r.data(out, in, 256)
			}
			if r.halted() {
				b.Fatal("fault")
			}
		})
	}
}

func TestStereoRoom(t *testing.T) {
	render := func(n int) []float32 {
		r := newRoom(8)
		x := make([]float32, 48000)
		x[0] = 1
		y := make([]float32, len(x))
		y[0] = 1
		for i := 0; i < len(x); i += n {
			end := min(len(x), i+n)
			if !r.process(x[i:end], y[i:end], false) {
				t.Fatal("fault")
			}
		}
		if x[0] != .92 || y[0] != .92 || slices.Equal(x, y) || slices.Max(x[1:600]) != 0 || slices.Max(x[600:4000]) <= 0 || slices.Max(x[40000:]) > 1e-5 {
			t.Fatal("impulse response")
		}
		return append(x, y...)
	}
	if !slices.Equal(render(256), render(17)) {
		t.Fatal("block dependence")
	}
}

func TestLiveRoomMute(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 256)
	r.configure(config.Audio{RoomPercent: 8})
	m := r.active.Load()
	m.SetMuted(false)
	in, out := make([]byte, 1024), make([]byte, 2048)
	copy(in, pcm(.5))
	r.data(out, in, 256)
	clear(in)
	m.SetMuted(true)
	r.data(out, in, 256)
	m.SetMuted(false)
	if testing.AllocsPerRun(100, func() {
		r.data(out, in, 256)
		if !bytes.Equal(out, make([]byte, 2048)) || r.halted() {
			t.Fatal("stale tail")
		}
	}) != 0 {
		t.Fatal("allocations")
	}
}

func TestOversampleBurstBudget(t *testing.T) {
	b := fadeBudget{period: 100, guard2x: true}
	for _, n := range []time.Duration{80, 81, 80, 95} {
		if !b.accept(n) {
			t.Fatal("isolated spike", n)
		}
	}
	if b.accept(81) {
		t.Fatal("consecutive spikes admitted")
	}
}

func TestLiveRoomRhythmAndFault(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 256)
	r.configure(config.Audio{RoomPercent: 100})
	m := r.active.Load()
	m.SetMuted(false)
	m.SetMetronome(120)
	in, out := make([]byte, 1024), make([]byte, 2048)
	r.data(out, in, 256)
	if !bytes.Equal(out[:8], pcm(.192, .192)) || m.TakePeaks().Output != .192 {
		t.Fatal("wet click or POST")
	}
	m.ToggleTuner()
	copy(in[255*4:], pcm(.25))
	r.data(out, in, 256)
	if !bytes.Equal(out[255*8:], pcm(.25, .25)) {
		t.Fatal("wet tuner")
	}
	m.ToggleTuner()
	copy(in, pcm(math.MaxFloat32, -math.MaxFloat32))
	r.data(out, in, 256)
	if r.fault.Load() != faultInference || !bytes.Equal(out, make([]byte, 2048)) {
		t.Fatal("nonfinite room")
	}
}

func TestLiveSoundTransition(t *testing.T) {
	path := t.TempDir() + "/test.nam"
	data := strings.Replace(doubleGainModel, "{", `{"metadata":{"input_level_dbu":15},`, 1)
	if err := os.WriteFile(path, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	spec := dsp.Rig{Blocks: []dsp.Block{{Kind: "nam", File: path, ID: "amp", Mix: 1}}}
	m := prepared(t, spec)
	r, _ := newRoute(1, 0, 256, m)
	if got := r.configure(config.Audio{AutoNAMDBu: new(11.), RoomPercent: 8}); got != -4 {
		t.Fatal(got)
	}
	m.SetMuted(false)
	r.data(make([]byte, 2048), pcm(make([]float32, 256)...), 256)
	next, err := spec.Prepare2x()
	if err != nil {
		t.Fatal(err)
	}
	probe, _ := newRoute(1, 0, 256, next)
	probe.setSound(r.sound)
	if probe.room == r.room || probe.room == nil || next.Correction(0).Input != -4 {
		t.Fatal("probe settings")
	}
	target := prepared(t, spec)
	if r.candidate(target).next.Correction(0).Input != -4 {
		t.Fatal("switch lost calibration")
	}
	in := make([]byte, 1024)
	copy(in, pcm(.25))
	r.data(make([]byte, 2048), in, 256)
	peaks := m.TakePeaks()
	if peaks.Input != .25 || math.Abs(float64(peaks.Output)-.5*.92*math.Pow(10, -4./20)) > 1e-7 {
		t.Fatal(peaks)
	}
}
