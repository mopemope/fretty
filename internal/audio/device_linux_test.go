//go:build cgo

package audio

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
)

func TestDuplexConfig(t *testing.T) {
	for _, name := range []string{"", "default", "@DEFAULT_SINK@", "bad\x00id", "sink.monitor", "YOUR_INPUT", "YOUR_OUTPUT", strings.Repeat("a", 256)} {
		if _, err := pulseID(name); err == nil {
			t.Fatalf("accepted %q", name)
		}
	}
	in, err := pulseID("alsa_input.usb-example")
	if err != nil {
		t.Fatal(err)
	}
	out, err := pulseID("alsa_output.usb-example")
	if err != nil {
		t.Fatal(err)
	}
	cfg := duplex(config.Audio{SampleRateHz: 48000, BlockFrames: 256}, &in, &out, 4)
	if cfg.DeviceType != malgo.Duplex || cfg.Capture.Channels != 4 || cfg.Playback.Channels != 2 ||
		cfg.Capture.Format != malgo.FormatF32 || cfg.Playback.Format != malgo.FormatF32 ||
		cfg.SampleRate != 48000 || cfg.PeriodSizeInFrames != 256 || cfg.NoFixedSizedCallback != 0 {
		t.Fatal("unexpected duplex config")
	}
	if (*malgo.DeviceID)(cfg.Capture.DeviceID) != &in || (*malgo.DeviceID)(cfg.Playback.DeviceID) != &out {
		t.Fatal("wrong device IDs")
	}
}

func TestPeriods(t *testing.T) {
	var p periods
	p.observe("[PulseAudio] Capture actual attr: maxlength=2048, fragsize=1024; periodSizeInFrames=128\n")
	p.observe("[PulseAudio] Playback actual attr: maxlength=4096, fragsize=-1; internalPeriodSizeInFrames=512\n")
	p.observe("[PulseAudio] Playback attr: periodSizeInFrames=256")
	if p.capture.Load() != 128 || p.playback.Load() != 512 {
		t.Fatal("incorrect periods")
	}
	var report bytes.Buffer
	reportPeriod(&report, "入力", 128, 256)
	reportPeriod(&report, "出力", 0, 256)
	if !strings.Contains(report.String(), "異なります") || !strings.Contains(report.String(), "取得不可") {
		t.Fatal(report.String())
	}
}

func TestControl(t *testing.T) {
	for _, commands := range []string{"unmute\nmute\nunmute\nquit\n", "unmute\n", "unmute\nother\n"} {
		r, _ := newBypassRoute(1, 0, 64)
		var w bytes.Buffer
		if err := control(context.Background(), r, strings.NewReader(commands), &w, ""); err != nil {
			t.Fatal(err)
		}
		out := pcm(1, 1)
		r.data(out, pcm(1), 1)
		if !bytes.Equal(out, pcm(0, 0)) || strings.Count(w.String(), "\n") != 1 {
			t.Fatal(w.String())
		}
	}
	r, _ := newBypassRoute(1, 0, 64)
	r.callbacks().Stop()
	if control(context.Background(), r, strings.NewReader(""), io.Discard, "") == nil {
		t.Fatal("ignored device stop")
	}
}

// BackendNull is the only backend allowed here. No host device is enumerated.
func TestNullDuplex(t *testing.T) {
	t.Run("bypass", func(t *testing.T) { testNullDuplex(t, "", .25) })
	t.Run("nam", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "test.nam")
		if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
			t.Fatal(err)
		}
		testNullDuplex(t, path, .5)
	})
}

func testNullDuplex(t *testing.T, path string, want float32) {
	mono, err := prepare(path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newRoute(2, 0, 256, mono)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &stream{ctx: ctx}
	defer func() {
		if err := s.close(); err != nil {
			t.Error(err)
		}
	}()
	s.route = r
	cfg := duplex(config.Audio{SampleRateHz: 48000, BlockFrames: 256}, new(malgo.DeviceID), new(malgo.DeviceID), 2)
	input := bytes.Repeat(pcm(.25, -.75), 256)
	silence := make([]byte, 256*8)
	stereo := bytes.Repeat(pcm(want, want), 256)
	var stage atomic.Uint32
	var mismatch atomic.Bool
	cb := r.callbacks()
	cb.Data = func(out, in []byte, n uint32) {
		if n > 256 || len(in) != int(n)*8 {
			clear(out)
			mismatch.Store(true)
			return
		}
		step := stage.Load()
		r.data(out, input[:n*8], n)
		if n == 0 || step >= 3 {
			return
		}
		expected := silence
		if step == 1 {
			expected = stereo
		}
		if !bytes.Equal(out, expected[:n*8]) {
			mismatch.Store(true)
		}
		r.mono.SetMuted(step != 0)
		stage.Add(1)
	}
	s.dev, err = malgo.InitDevice(ctx.Context, cfg, cb)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.dev.Start(); err != nil {
		t.Fatal(err)
	}
	s.started = true
	deadline := time.Now().Add(2 * time.Second)
	for stage.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if stage.Load() < 3 || mismatch.Load() || r.fault.Load() != 0 {
		t.Fatalf("stage=%d mismatch=%v fault=%d", stage.Load(), mismatch.Load(), r.fault.Load())
	}
}
