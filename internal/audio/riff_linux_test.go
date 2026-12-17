//go:build cgo

package audio

import (
	"bytes"
	"math"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
)

func TestRiff(t *testing.T) {
	var id malgo.DeviceID
	cfg := riffDevice(config.Audio{SampleRateHz: 48000, BlockFrames: 256}, &id)
	if cfg.DeviceType != malgo.Playback || cfg.Playback.Channels != 2 || cfg.Playback.Format != malgo.FormatF32 || (*malgo.DeviceID)(cfg.Playback.DeviceID) != &id {
		t.Fatal("expected playback only on the configured sink")
	}
	r, err := newNAMRoute(1, 0, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	cb := riffCallback(r)
	out := make([]byte, 256*8)
	silent := make([]byte, len(out))
	cb(out, nil, 256)
	if p := r.active.Load().TakePeaks(); p.Input == 0 || p.Output != 0 || !bytes.Equal(out, silent) {
		t.Fatal(p)
	}
	r.active.Load().SetMuted(false)
	cb(out, nil, 256)
	if p := r.active.Load().TakePeaks(); p.Output == 0 || bytes.Equal(out, silent) {
		t.Fatal(p)
	}
	for i := 0; i < len(out); i += 8 {
		if !bytes.Equal(out[i:i+4], out[i+4:i+8]) {
			t.Fatal("stereo mismatch")
		}
	}
	if n := testing.AllocsPerRun(100, func() { cb(out, nil, 256) }); n != 0 {
		t.Fatalf("%g allocs/op", n)
	}
	r.active.Load().SetMuted(true)
	cb(out, nil, 256)
	if !bytes.Equal(out, silent) || r.fault.Load() != 0 {
		t.Fatal("mute failed")
	}
	r.active.Load().SetMuted(false)
	cb(out, nil, 257)
	if r.fault.Load() != faultBuffer || !bytes.Equal(out, silent) {
		t.Fatal("oversized callback")
	}
}

func TestNullRiff(t *testing.T) {
	r, err := newNAMRoute(1, 0, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &stream{ctx: ctx, route: r}
	defer func() {
		if err := r.finalError(nil, s.close()); err != nil {
			t.Error(err)
		}
	}()
	cfg := riffDevice(config.Audio{SampleRateHz: 48000, BlockFrames: 256}, new(malgo.DeviceID))
	cb := r.callbacks(nil)
	cb.Data = riffCallback(r)
	s.dev, err = malgo.InitDevice(ctx.Context, cfg, cb)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.dev.Start(); err != nil {
		t.Fatal(err)
	}
	s.started = true
	for _, muted := range []bool{true, false, true} {
		r.active.Load().SetMuted(muted)
		r.active.Load().TakePeaks()
		deadline := time.Now().Add(2 * time.Second)
		for {
			time.Sleep(10 * time.Millisecond)
			p := r.active.Load().TakePeaks()
			if p.Input > 0 && (p.Output == 0) == muted {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("muted=%v peaks=%v", muted, p)
			}
		}
	}
}

func TestRiffBypassLevel(t *testing.T) {
	r, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	cb := riffCallback(r)
	out := make([]byte, 256*8)
	r.active.Load().SetBypass(true)
	cb(out, nil, 256)
	if p := r.active.Load().TakePeaks(); p.Output != 0 {
		t.Fatal(p)
	}
	r.active.Load().SetMuted(false)
	check := func(db float64) {
		t.Helper()
		cb(out, nil, 256)
		p := r.active.Load().TakePeaks()
		got := 20 * math.Log10(float64(p.Output)/float64(p.Input))
		if !(math.Abs(got-db) < 0.001) {
			t.Fatalf("got %g dB, want %g dB", got, db)
		}
	}
	check(7.4)
	r.active.Load().SetGains(0, 7)
	check(14.4)
	r.active.Load().SetBypass(false)
	cb(out, nil, 256) // finish the crossfade
	r.active.Load().TakePeaks()
	check(7 + 20*math.Log10(2))
}
