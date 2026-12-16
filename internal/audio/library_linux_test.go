//go:build cgo

package audio

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
)

type libraryScreen chan string

func (s libraryScreen) Write(data []byte) (int, error) {
	if bytes.Contains(data, []byte("MUTED")) && bytes.Contains(data, []byte("FRETTY")) || bytes.Contains(data, []byte("PREVIEW")) {
		select {
		case s <- string(data):
		default:
		}
	}
	return len(data), nil
}

// Drive the actual terminal supervisor through preview, cancellation and quit.
// The only device factory used by this test is malgo's Null backend.
func TestNullLibraryRestart(t *testing.T) { nullLibrary(t, false, false) }
func TestNullLibraryLive(t *testing.T)    { nullLibrary(t, true, false) }

func TestNullLibraryOversample(t *testing.T) { nullLibrary(t, true, true) }

func nullLibrary(t *testing.T, live, oversample bool) {
	dir := t.TempDir()
	path := filepath.Join(dir, "amp.nam")
	if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Oversample: oversample, LibraryDir: dir, Audio: config.Audio{SampleRateHz: 48000, BlockFrames: 128},
		Preset: config.Preset{Name: "Original", Rig: &dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}}}
	var last *route
	starts := 0
	start := func(a config.Audio, m *dsp.Mono, _ io.Writer, _ *diagnostics, _ riffSource, an *analysis) (*stream, error) {
		if last != nil && (!last.closing.Load() || !last.stopped.Load()) {
			return nil, fmt.Errorf("previous callbacks still active")
		}
		x := []float32{.1}
		if !m.Process(x, x) || x[0] != 0 {
			return nil, fmt.Errorf("unmuted restart")
		}
		r, err := newRoute(2, 0, 128, m)
		if err != nil {
			return nil, err
		}
		r.analysis = an
		ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
		if err != nil {
			return nil, err
		}
		s := &stream{ctx: ctx, route: r}
		s.dev, err = malgo.InitDevice(ctx.Context, duplex(a, new(malgo.DeviceID), new(malgo.DeviceID), 2), r.callbacks(nil))
		if err == nil {
			err = s.dev.Start()
		}
		if err != nil {
			s.close()
			return nil, err
		}
		s.started = true
		last = r
		starts++
		return s, nil
	}
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer keys.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	screen := make(libraryScreen, 1)
	done := make(chan error, 1)
	go func() { done <- runWith(ctx, cfg, in, screen, true, "", start) }()
	sequence := []string{"idv", "n", "q"}
	if live {
		sequence = []string{"ugdv", "q"}
		if oversample {
			sequence = []string{"ugv", "q"}
		} // Keep the same resampling latency.
	}
	for _, key := range sequence {
		select {
		case frame := <-screen:
			if live && key == "q" && !bytes.Contains([]byte(frame), []byte("PREVIEW")) {
				t.Fatalf("not preview %q", frame)
			}
			if _, err := keys.WriteString(key); err != nil {
				t.Fatal(err)
			}
		case err := <-done:
			t.Fatalf("before %s: %v", key, err)
		case <-ctx.Done():
			t.Fatalf("timeout before %s", key)
		}
	}
	err = <-done
	valid := starts == 3
	if live {
		// A loaded host may legitimately miss the budget.
		valid = starts == 1 || starts == 2
		if starts == 1 && last.completed.Load() != 1 {
			t.Fatal("no completion")
		}
		t.Logf("streams=%d acknowledged=%d delay=%d", starts, last.completed.Load(), last.active.Load().OversampleDelay())
	}
	if err != nil || ctx.Err() != nil || !valid || !last.stopped.Load() {
		t.Fatalf("starts=%d err=%v context=%v", starts, err, ctx.Err())
	}
}
