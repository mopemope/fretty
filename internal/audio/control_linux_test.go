//go:build cgo

package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/mopemope/fretty.go/internal/config"
	diagread "github.com/mopemope/fretty.go/internal/diagnostics"
	"github.com/mopemope/fretty.go/internal/dsp"
)

// A pipe consumer may stop reading after the startup prompt. Simulate audio
// callbacks independently of the command loop without opening any device.
func TestControlBlockedOutput(t *testing.T) {
	for _, stop := range []string{"mute", "quit", "EOF", "cancel", "unknown"} {
		t.Run(stop, func(t *testing.T) {
			r, _ := newBypassRoute(1, 0, 64)
			in, commands := io.Pipe()
			defer in.Close()
			defer commands.Close()
			messages, w := io.Pipe()
			defer messages.Close()
			defer w.Close()
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { done <- control(ctx, r, in, w, "") }()
			go func() {
				// Consume just the first write, then leave the output pipe blocked.
				messages.Read(make([]byte, 1024))
				io.WriteString(commands, "unmute\n")
			}()
			out := pcm(0, 0)
			input := pcm(.5)
			waitFor := func(want []byte) {
				t.Helper()
				deadline := time.Now().Add(time.Second)
				for {
					r.data(out, input, 1)
					if bytes.Equal(out, want) {
						return
					}
					if time.Now().After(deadline) {
						t.Fatalf("output still %x, want %x", out, want)
					}
					time.Sleep(time.Millisecond)
				}
			}
			waitFor(pcm(.5, .5))
			switch stop {
			case "cancel":
				cancel()
			case "EOF":
				commands.Close()
			default:
				go io.WriteString(commands, stop+"\n")
			}
			waitFor(pcm(0, 0))
			if stop == "mute" || stop == "unknown" {
				cancel()
			}
			select {
			case err := <-done:
				if err != nil {
					t.Fatal(err)
				}
			case <-time.After(time.Second):
				t.Fatal("control did not stop")
			}
		})
	}
}

// The downstream process can stop reading before even the first write finishes.
func TestBlockedStartup(t *testing.T) {
	for _, stop := range []string{"cancel", "timeout"} {
		t.Run(stop, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				r, _ := newBypassRoute(1, 0, 64)
				messages, w := io.Pipe()
				defer messages.Close()
				defer w.Close()
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				done := make(chan error, 1)
				commands := strings.NewReader("unmute\n")
				go func() { done <- control(ctx, r, commands, w, "device report\n") }()
				// Consume one byte, leaving the writer blocked on the rest of the report.
				if _, err := io.ReadFull(messages, make([]byte, 1)); err != nil {
					t.Fatal(err)
				}
				if stop == "cancel" {
					cancel()
				}
				select {
				case err := <-done:
					if (err != nil) != (stop == "timeout") {
						t.Fatalf("unexpected result: %v", err)
					}
				case <-time.After(3 * time.Second):
					t.Fatal("shutdown blocked by startup output")
				}
				if commands.Len() != len("unmute\n") {
					t.Fatal("read command before startup completed")
				}
			})
		})
	}
}

func TestControlFaultReason(t *testing.T) {
	for _, tc := range []struct {
		name string
		want error
	}{
		{"buffer", errBuffer}, {"inference", errInference},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := newNAMRoute(1, 0, 1, []byte(doubleGainModel))
			if err != nil {
				t.Fatal(err)
			}
			r.active.Load().SetMuted(false)
			out := pcm(1, 1)
			if tc.want == errBuffer {
				r.data(out, nil, 1)
			} else {
				r.data(out, pcm(math.MaxFloat32), 1)
			}
			if !bytes.Equal(out, pcm(0, 0)) {
				t.Fatal("fault did not silence output")
			}
			// Neither a subsequent malformed block nor the stop callback may mask the first fault.
			r.data(out, nil, 1)
			r.callbacks(nil).Stop()
			err = control(context.Background(), r, strings.NewReader("quit\n"), io.Discard, "")
			if err != tc.want {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
		})
	}
}

func TestUnexpectedStopDuringExit(t *testing.T) {
	for _, mode := range []string{"off", "on"} {
		for _, exit := range []string{"quit", "EOF", "cancel"} {
			t.Run(mode+"/"+exit, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) {
					r, _ := newBypassRoute(1, 0, 64)
					var d *diagnostics
					if mode == "on" {
						d = newDiagnostics(config.Config{}, false)
					}
					cb := r.callbacks(d)
					in, commands := io.Pipe()
					defer in.Close()
					defer commands.Close()
					ctx, cancel := context.WithCancel(context.Background())
					defer cancel()
					done := make(chan error, 1)
					go func() { done <- control(ctx, r, in, io.Discard, "") }()
					// Stop after streamError has passed but before the next polling tick.
					synctest.Wait()
					cb.Stop()
					switch exit {
					case "quit":
						io.WriteString(commands, "quit\n")
					case "EOF":
						commands.Close()
					case "cancel":
						cancel()
					}
					controlErr := <-done
					if d != nil {
						d.afterStop()
						if d.fault.Kind != "stopped" {
							t.Fatal(d.fault)
						}
					}
					if err := r.finalError(controlErr, nil); !errors.Is(err, errStopped) {
						t.Fatalf("unexpected stop lost on exit: %v", err)
					}
				})
			})
		}
	}
}

func TestPresetModelFailure(t *testing.T) {
	// The example IDs reject device initialization even if preparation regresses.
	cfg, err := config.Load("../../examples/config.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg.Preset = config.Preset{Name: "Clean", ModelFile: filepath.Join(t.TempDir(), "missing.nam"), OutputDB: -6}
	var out bytes.Buffer
	if err := Run(context.Background(), cfg, nil, &out, true, "", nil); !errors.Is(err, os.ErrNotExist) || out.Len() != 0 {
		t.Fatalf("missing preset model: %v, stdout=%q", err, out.String())
	}
	if err := os.WriteFile(cfg.ModelFile, []byte("broken"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := Run(context.Background(), cfg, nil, &out, true, "", nil); err == nil || !strings.Contains(err.Error(), "NAM model") || out.Len() != 0 {
		t.Fatalf("invalid preset model: %v, stdout=%q", err, out.String())
	}
}

func TestPresetBeforeOpen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.nam")
	if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
		t.Fatal(err)
	}
	mono, err := prepare(config.Preset{Name: "Clean", ModelFile: path, InputDB: -20, OutputDB: -6})
	if err != nil {
		t.Fatal(err)
	}
	// Check before newRoute or the panel can request mute or change gains.
	in, out := []float32{.5}, []float32{1}
	if !mono.Process(out, in) || out[0] != 0 {
		t.Fatal("not muted after preparation", out)
	}
	mono.SetMuted(false)
	if !mono.Process(out, in) || out[0] != .1*float32(math.Pow(10, -6.0/20)) {
		t.Fatal("wrong startup gains", out)
	}
}

func TestTunerWorkerLifetime(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a := &analysis{}
		join := a.start()
		synctest.Wait()
		time.Sleep(time.Second)
		synctest.Wait()
		if !a.lastPoll.IsZero() {
			t.Fatal("idle tuner woke up")
		}
		for range 2 {
			a.setActive(true)
			synctest.Wait()
			time.Sleep(15 * time.Millisecond)
			synctest.Wait()
			if time.Since(a.lastPoll) != 5*time.Millisecond {
				t.Fatal("active tuner missed tick")
			}
			a.setActive(false)
			synctest.Wait()
			last := a.lastPoll
			time.Sleep(time.Second)
			synctest.Wait()
			if a.lastPoll != last {
				t.Fatal("inactive tuner polled")
			}
		}
		join()
		// A leaked ticker loop would keep changing lastPoll or race with this read.
		last := a.lastPoll
		time.Sleep(30 * time.Millisecond)
		synctest.Wait()
		if a.lastPoll != last {
			t.Fatal("worker survived join")
		}
	})
	synctest.Test(t, func(t *testing.T) {
		// pulseID rejects the placeholder before any backend is initialized.
		cfg := config.Config{Audio: config.Audio{InputDevice: "YOUR_INPUT"}}
		if err := Run(context.Background(), cfg, nil, io.Discard, true, "", nil); err == nil || !strings.Contains(err.Error(), "input_device") {
			t.Fatal(err)
		}
		// synctest requires all worker goroutines to exit.
	})
}

func TestPreparedNAMStartsMuted(t *testing.T) {
	p := config.Preset{ModelFile: "../nam/testdata/synthetic.nam"}
	mono, err := PrepareNAM(p, true)
	if err != nil || !mono.Muted() {
		t.Fatal(mono, err)
	}
	// The CLI already prepared the model. Playback must use that exact
	// instance even when the original path can no longer be reopened.
	p.ModelFile = filepath.Join(t.TempDir(), "unavailable.nam")
	cfg := config.Config{Audio: config.Audio{BlockFrames: 256}, Preset: p}
	opened := errors.New("fake opener reached")
	start := func(a config.Audio, got *dsp.Mono, _ io.Writer, _ *diagnostics, _ riffSource, _ *analysis, _ *recorder) (*stream, error) {
		if got != mono || !got.Muted() || a.BlockFrames != 256 {
			t.Fatal("prepared processor or session frame size was lost")
		}
		return nil, opened
	}
	if err := runWith(t.Context(), cfg, nil, io.Discard, true, "", mono, start); !errors.Is(err, opened) {
		t.Fatal(err)
	}
}

// cancelAfter reports cancellation from its nth Err call onward, so a test
// can stop exactly when preparation first checks the context.
type cancelAfter struct {
	context.Context
	n     int32
	calls atomic.Int32
}

func (c *cancelAfter) Err() error {
	if c.calls.Add(1) >= c.n {
		return context.Canceled
	}
	return nil
}

func TestOversampleCancelIsNotModelFailure(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	start := func(config.Audio, *dsp.Mono, io.Writer, *diagnostics, riffSource, *analysis, *recorder) (*stream, error) {
		t.Fatal("opened a device after cancellation")
		return nil, nil
	}
	audio := config.Audio{SampleRateHz: 48000, BlockFrames: 128}
	cfg := config.Config{Oversample: "2", Audio: audio, Preset: config.Preset{Name: "Amp", ModelFile: "../nam/testdata/synthetic.nam"}}
	d := newDiagnostics(cfg, true)
	ctx := &cancelAfter{Context: context.Background(), n: 2}
	if err := runStream(ctx, cfg, nil, io.Discard, true, d, nil, nil, start, nil, nil); err != nil || d.fault.Kind != "" || ctx.calls.Load() < 3 {
		t.Fatal(err, d.fault, ctx.calls.Load())
	}

	pathReport := filepath.Join(t.TempDir(), "cancelled.json")
	f, err := os.Create(pathReport)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.finish(f, time.Second); err != nil {
		t.Fatal(err)
	}
	var compared bytes.Buffer
	if err := diagread.Compare(&compared, []string{pathReport, pathReport}); err != nil {
		t.Fatalf("cannot read cancelled preflight report: %v", err)
	}

	// The Library session prepares through the same 2x preflight.
	dir := t.TempDir()
	path := filepath.Join(dir, "amp.nam")
	if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
		t.Fatal(err)
	}
	cfg = config.Config{Oversample: "2", LibraryDir: dir, Audio: audio,
		Preset: config.Preset{Name: "Original", Rig: &dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}}}
	report := filepath.Join(t.TempDir(), "switch.json")
	ctx = &cancelAfter{Context: context.Background(), n: 2}
	if err := runWith(ctx, cfg, nil, io.Discard, true, report, nil, start); err != nil || ctx.calls.Load() < 3 {
		t.Fatal(err, ctx.calls.Load())
	}
	data, err := os.ReadFile(report)
	if err != nil || bytes.Contains(data, []byte("setup_error")) {
		t.Fatal(string(data), err)
	}
}
