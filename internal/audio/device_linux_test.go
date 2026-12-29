//go:build cgo

package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/tui"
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
	reportPeriod(&report, "Input", 128, 256)
	reportPeriod(&report, "Output", 0, 256)
	if !strings.Contains(report.String(), "Input period 128 frames (requested 256)") || !strings.Contains(report.String(), "Output period unavailable") {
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
	r.callbacks(nil).Stop()
	if control(context.Background(), r, strings.NewReader(""), io.Discard, "") == nil {
		t.Fatal("ignored device stop")
	}
}

// BackendNull is the only backend allowed here. No host device is enumerated.
func TestNullDuplex(t *testing.T) {
	t.Run("variable", func(t *testing.T) {
		t.Setenv("FRETTY_VARIABLE_CALLBACK", "1")
		d := newDiagnostics(config.Config{Audio: config.Audio{BlockFrames: 256}}, false)
		testNullDuplex(t, config.Preset{}, .25, d)
		if !d.Variable {
			t.Fatal("variable callbacks disabled")
		}
	})
	t.Run("bypass", func(t *testing.T) {
		testNullDuplex(t, config.Preset{}, .25, nil)
		testNullDuplex(t, config.Preset{}, .25, newDiagnostics(config.Config{}, true))
	})
	t.Run("nam", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "test.nam")
		if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
			t.Fatal(err)
		}
		preset := config.Preset{ModelFile: path}
		testNullDuplex(t, preset, .5, nil)
		testNullDuplex(t, preset, .5, newDiagnostics(config.Config{Preset: preset}, true))
		t.Run("preset", func(t *testing.T) {
			// The device file and preset live in different directories.
			cfg, err := config.Load("../../examples/config.json")
			if err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(filepath.Dir(path), "clean.json")
			if err := os.WriteFile(file, []byte(`{"schema_version":1,"name":"Clean","model_file":"test.nam","input_db":0,"output_db":-6}`), 0600); err != nil {
				t.Fatal(err)
			}
			cfg.Preset, err = config.LoadPreset(file)
			if err != nil {
				t.Fatal(err)
			}
			testNullDuplex(t, cfg.Preset, .5*float32(math.Pow(10, -6.0/20)), newDiagnostics(cfg, true))
		})
	})
}

func testNullDuplex(t *testing.T, preset config.Preset, want float32, d *diagnostics) {
	mono, err := prepare(preset)
	if err != nil {
		t.Fatal(err)
	}
	frames := 256
	if d != nil && d.Requested != 0 {
		frames = d.Requested
	}
	r, err := newRoute(2, 0, frames, mono)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &stream{ctx: ctx, diagnostics: d}
	defer func() {
		closeErr := s.close()
		if err := r.finalError(nil, closeErr); err != nil {
			t.Error(err)
		}
		if d != nil && (d.Count == 0 || d.fault.Kind != "" || len(d.Mute) < 3 || d.Mute[0].Kind != "mute" || d.Mute[1].Kind != "unmute" || d.Mute[2].Kind != "mute") {
			t.Errorf("callbacks=%d fault=%v mute=%v", d.Count, d.fault, d.Mute)
		}
	}()
	s.route = r
	cfg := duplex(config.Audio{SampleRateHz: 48000, BlockFrames: frames}, new(malgo.DeviceID), new(malgo.DeviceID), 2)
	r.configureVariable(&cfg, d)
	frames = len(r.scratch)
	input := bytes.Repeat(pcm(.25, -.75), frames)
	silence := make([]byte, frames*8)
	stereo := bytes.Repeat(pcm(want, want), frames)
	var stage atomic.Uint32
	attenuated := bytes.Repeat(pcm(want*.1, want*.1), frames)
	var level atomic.Int32
	var mismatch atomic.Bool
	cb := r.callbacks(d)
	data := cb.Data
	cb.Data = func(out, in []byte, n uint32) {
		if n > uint32(frames) || len(in) != int(n)*8 {
			clear(out)
			mismatch.Store(true)
			return
		}
		step := stage.Load()
		data(out, input[:n*8], n)
		if step >= 3 && n > 0 {
			switch {
			case bytes.Equal(out, silence[:n*8]):
				level.Store(0)
			case bytes.Equal(out, stereo[:n*8]):
				level.Store(1)
			case bytes.Equal(out, attenuated[:n*8]):
				level.Store(2)
			default:
				level.Store(-1)
			}
			return
		}
		if n == 0 {
			return
		}
		expected := silence
		if step == 1 {
			expected = stereo
		}
		if !bytes.Equal(out, expected[:n*8]) {
			mismatch.Store(true)
		}
		r.active.Load().SetMuted(step != 0)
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

	// Drain the earlier unmuted block. The first UI reading must come
	// from callbacks running while the stream is muted.
	r.active.Load().TakePeaks()
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer keys.Close()
	name := "BYPASS"
	if preset.ModelFile != "" {
		name = filepath.Base(preset.ModelFile)
		if preset.Name != "" {
			name = preset.Name + " / " + name
		}
	}
	screen := &screenProbe{name: name, ready: make(chan struct{}), meter: make(chan struct{}, 1)}
	life, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	done := make(chan error, 1)
	go func() { done <- controlTUI(life, r, in, screen, "", preset, nil, nil, nil, nil); close(done) }()
	defer func() { cancel(); <-done }()
	select {
	case <-screen.ready:
	case err := <-done:
		t.Fatalf("panel exited before first frame: %v", err)
	case <-life.Done():
		t.Fatal("missing model in first frame")
	}
	select {
	case <-screen.meter:
		if level.Load() != 0 {
			t.Fatal("audible while checking input meter")
		}
	case <-life.Done():
		t.Fatal("missing muted .25 input peak (-12.0 dBFS)")
	}
	for _, step := range []struct {
		keys  string
		level int32
	}{
		{"u", 1}, {strings.Repeat("\x1b[D", 20), 2}, {"00", 1}, {"m", 0}, {"u", 1}, {"q", 0},
	} {
		if _, err := keys.WriteString(step.keys); err != nil {
			t.Fatal(err)
		}
		for level.Load() != step.level {
			if life.Err() != nil {
				t.Fatalf("no stereo transition for %q, got level %d", step.keys, level.Load())
			}
			time.Sleep(time.Millisecond)
		}
	}
	if err := <-done; err != nil || life.Err() != nil {
		t.Fatalf("panel exit %v, context %v", err, life.Err())
	}
}

type screenProbe struct {
	name  string
	ready chan struct{}
	meter chan struct{}
}

func (s *screenProbe) Write(b []byte) (int, error) {
	if bytes.Contains(b, []byte("-12.0")) {
		select {
		case s.meter <- struct{}{}:
		default:
		}
	}
	if bytes.Contains(b, []byte(s.name)) {
		select {
		case <-s.ready:
		default:
			close(s.ready)
		}
	}
	return len(b), nil
}

func TestTUIStreamFault(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 64)
	r.analysis = &analysis{}
	join := r.analysis.start()
	defer join()
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer keys.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	screen := &screenProbe{name: "BYPASS", ready: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- controlTUI(ctx, r, in, screen, "", config.Preset{}, nil, nil, nil, nil) }()
	select {
	case <-screen.ready:
		if _, err := keys.WriteString("tu"); err != nil {
			t.Fatal(err)
		}
		for r.active.Load().Generation() == 0 && ctx.Err() == nil {
			time.Sleep(time.Millisecond)
		}
		r.data(nil, nil, 1)
		if r.analysis.write.Load() != 0 {
			t.Fatal("invalid buffer published")
		}
	case <-ctx.Done():
		t.Fatal("no frame")
	}
	if err := <-done; err != errBuffer || ctx.Err() != nil {
		t.Fatalf("fault = %v, context %v", err, ctx.Err())
	}
}

// Losing the controlling terminal must not leave an audible stream running.
func TestTUIInputEOF(t *testing.T) {
	t.Run("bypass", func(t *testing.T) { testTUIInputEOF(t, config.Preset{}, "BYPASS", .25) })
	t.Run("preset", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "test.nam")
		if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
			t.Fatal(err)
		}
		testTUIInputEOF(t, config.Preset{Name: "Clean", ModelFile: path, OutputDB: -6}, "Clean / test.nam", .5*float32(math.Pow(10, -6.0/20)))
	})
}

func testTUIInputEOF(t *testing.T, preset config.Preset, name string, want float32) {
	mono, err := prepare(preset)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newRoute(1, 0, 64, mono)
	if err != nil {
		t.Fatal(err)
	}
	r.analysis = &analysis{}
	join := r.analysis.start()
	defer join()
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer keys.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	screen := &screenProbe{name: name, ready: make(chan struct{})}
	done := make(chan error, 1)
	go func() { done <- controlTUI(ctx, r, in, screen, "", preset, nil, nil, nil, nil); close(done) }()
	defer func() { cancel(); <-done }()
	select {
	case <-screen.ready:
	case <-ctx.Done():
		t.Fatal("no frame")
	}
	if _, err := keys.WriteString("u"); err != nil {
		t.Fatal(err)
	}
	out := pcm(0, 0)
	for {
		r.data(out, pcm(.25), 1)
		if bytes.Equal(out, pcm(want, want)) {
			break
		}
		if ctx.Err() != nil {
			t.Fatal("not unmuted")
		}
		time.Sleep(time.Millisecond)
	}
	if _, err := keys.WriteString("t"); err != nil {
		t.Fatal(err)
	}
	for r.active.Load().Generation() == 0 && ctx.Err() == nil {
		time.Sleep(time.Millisecond)
	}
	for range 4 {
		buf := make([]byte, 64*8)
		r.data(buf, bytes.Repeat(pcm(.25), 64), 64)
		copy(out, buf[len(buf)-8:])
	}
	dry := float32(.25) * float32(math.Pow(10, float64(preset.OutputDB)/20))
	if !bytes.Equal(out, pcm(dry, dry)) {
		t.Fatal("dry before EOF", out)
	}
	if err := keys.Close(); err != nil {
		t.Fatal(err)
	}
	err = <-done
	if ctx.Err() != nil {
		t.Fatal("TUI kept running after input EOF")
	}
	if !errors.Is(err, io.EOF) {
		t.Fatalf("expected terminal disconnect error, got %v", err)
	}
	r.data(out, pcm(.25), 1)
	if !bytes.Equal(out, pcm(0, 0)) {
		t.Fatal("still audible after EOF")
	}
}

func TestNullTuner(t *testing.T) {
	for name, diagnostic := range map[string]bool{"diagnostics": true, "normal": false} {
		t.Run(name, func(t *testing.T) {
			r, err := newNAMRoute(2, 1, 256, []byte(doubleGainModel))
			if err != nil {
				t.Fatal(err)
			}
			ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
			if err != nil {
				t.Fatal(err)
			}
			a := &analysis{}
			r.analysis = a
			stop := a.start()
			defer stop()
			s := &stream{ctx: ctx, route: r}
			defer func() {
				if err := s.close(); err != nil {
					t.Error(err)
				}
			}()
			audio := config.Audio{SampleRateHz: 48000, BlockFrames: 256}
			if diagnostic {
				s.diagnostics = newDiagnostics(config.Config{Audio: audio}, true)
			}
			cfg := duplex(audio, new(malgo.DeviceID), new(malgo.DeviceID), 2)
			cb := r.callbacks(s.diagnostics)
			data := cb.Data
			pos := 0
			var mismatch atomic.Bool
			cb.Data = func(out, in []byte, n uint32) {
				for i := 0; i < len(in); i += 8 {
					for j, hz := range [...]float64{440, 110} {
						x := float32(.25 * math.Sin(2*math.Pi*hz*float64(pos)/48000))
						binary.NativeEndian.PutUint32(in[i+j*4:], math.Float32bits(x))
					}
					pos++
				}
				data(out, in, n)
				for _, v := range out {
					if v != 0 {
						mismatch.Store(true)
					}
				}
			}
			s.dev, err = malgo.InitDevice(ctx.Context, cfg, cb)
			if err != nil {
				t.Fatal(err)
			}
			if err = s.dev.Start(); err != nil {
				t.Fatal(err)
			}
			s.started = true
			for range 2 {
				gen := r.active.Load().ToggleTuner()
				a.setActive(true)
				deadline := time.Now().Add(3 * time.Second)
				for a.latest().Generation != gen && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				p := a.latest()
				if p.Generation != gen || p.Note != "A2" || mismatch.Load() {
					t.Fatal(p)
				}
				r.active.Load().ToggleTuner()
				a.setActive(false)
			}
		})
	}
}

func TestTerminalInputConcurrentClose(t *testing.T) {
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer keys.Close()
	input := tui.TerminalInput{File: in}
	fd := in.Fd()
	if input.Fd() != fd {
		t.Fatal("wrong terminal descriptor")
	}
	start := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		<-start
		done <- in.Close()
	}()
	close(start)
	for range 100 {
		got := input.Fd()
		if got == ^uintptr(0) {
			break
		}
		if got != fd {
			t.Fatalf("unexpected descriptor %d", got)
		}
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if input.Fd() != ^uintptr(0) {
		t.Fatal("returned closed descriptor")
	}
}

func TestDuplexScheduling(t *testing.T) {
	for _, value := range []string{"", "true", "0", "1"} {
		t.Setenv("FRETTY_AUDIO_RT", value)
		want := malgo.ThreadPriorityDefault
		if value == "1" {
			want = malgo.ThreadPriorityRealtime
		}
		if duplexContext(false).ThreadPriority != want || duplexContext(true).ThreadPriority != malgo.ThreadPriorityDefault {
			t.Fatal(value)
		}
	}
}
