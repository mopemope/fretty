//go:build cgo

package audio

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	compare "github.com/mopemope/fretty/internal/diagnostics"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

type libraryScreen chan string

func (s libraryScreen) Write(data []byte) (int, error) {
	if bytes.Contains(data, []byte("Muted")) && bytes.Contains(data, []byte("FRETTY")) || bytes.Contains(data, []byte("y Keep / n Revert")) ||
		bytes.Contains(data, []byte("Muted restart")) || bytes.Contains(data, []byte("Original Rig restored")) {
		select {
		case s <- string(data):
		default:
		}
	}
	return len(data), nil
}

// Drive the actual terminal supervisor through preview, cancellation and quit.
// The only device factory used by this test is malgo's Null backend.
func TestNullLibraryRestart(t *testing.T)        { nullLibrary(t, "restart") }
func TestNullLibraryRestartFailure(t *testing.T) { nullLibrary(t, "failure") }
func TestNullLibraryLive(t *testing.T)           { nullLibrary(t, "live") }

func TestNullLibraryAuto(t *testing.T)       { nullLibrary(t, "auto") }
func TestNullLibraryFourfold(t *testing.T)   { nullLibrary(t, "4") }
func TestNullLibraryOversample(t *testing.T) { nullLibrary(t, "oversample") }

func TestNullLibraryFallback(t *testing.T)           { nullLibrary(t, "bypass") }
func TestNullLibraryWithoutDiagnostics(t *testing.T) { nullLibrary(t, "off") }

func TestNullTonePackRestart(t *testing.T)        { nullLibrary(t, "pack") }
func TestNullTonePackRestartFailure(t *testing.T) { nullLibrary(t, "pack-failure") }

func nullLibrary(t *testing.T, mode string) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	pack := mode == "pack" || mode == "pack-failure"
	live := !pack && mode != "restart" && mode != "off" && mode != "failure"
	openErr := errors.New("replacement open failed")
	oversample := mode == "oversample" || mode == "4" || mode == "auto"
	dir := t.TempDir()
	path := filepath.Join(dir, "amp.nam")
	if err := os.WriteFile(path, []byte(doubleGainModel), 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{LibraryDir: dir, Audio: config.Audio{SampleRateHz: 48000, BlockFrames: 128, MatchRigLevels: mode == "live" || mode == "restart"},
		Preset: config.Preset{Name: "Original", Rig: &dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}}}
	if mode == "4" || mode == "auto" {
		cfg.Oversample = mode
	} else if oversample {
		cfg.Oversample = "2"
	}
	if pack {
		cfg.LibraryDir, cfg.ConfiguredLibrary = "", true
		cfg.RigDir, cfg.ModelDir = t.TempDir(), dir
		if err := os.WriteFile(filepath.Join(dir, "alternate.nam"), []byte(doubleGainModel+" "), 0600); err != nil {
			t.Fatal(err)
		}
	}
	var last *route
	starts, attempts := 0, 0
	start := func(a config.Audio, m *dsp.Mono, _ io.Writer, d *diagnostics, _ riffSource, an *analysis, rec *recorder) (*stream, error) {
		if rec == nil || rec.Status().Busy() {
			return nil, fmt.Errorf("expected an idle library recorder")
		}
		if last != nil && (!last.closing.Load() || !last.stopped.Load()) {
			return nil, fmt.Errorf("previous callbacks still active")
		}
		x := []float32{.1}
		if !m.Process(x, x) || x[0] != 0 {
			return nil, fmt.Errorf("unmuted restart")
		}
		attempts++
		if (mode == "failure" || mode == "pack-failure") && attempts == 2 {
			return nil, openErr
		}
		r, err := newRoute(2, 0, 128, m)
		if err != nil {
			return nil, err
		}
		r.analysis, r.recording = an, rec
		ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
		if err != nil {
			return nil, err
		}
		s := &stream{ctx: ctx, route: r, diagnostics: d}
		s.dev, err = malgo.InitDevice(ctx.Context, duplex(a, new(malgo.DeviceID), new(malgo.DeviceID), 2), r.callbacks(d))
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
	report := filepath.Join(t.TempDir(), "switch.json")
	if mode == "pack" {
		report = ""
	}
	if mode == "off" {
		cfg.LibraryDir = ""
		cfg.ConfiguredLibrary = true
		cfg.ModelDir, cfg.RigDir = dir, t.TempDir()
		report = ""
	}
	go func() { defer close(done); done <- runWith(ctx, cfg, in, screen, true, report, nil, start) }()
	// On timeout, join the terminal reader before closing its input pipe.
	defer func() { cancel(); <-done }()
	if pack {
		steps := []struct{ want, send string }{
			{"FRETTY", "i\x1b[17~\r"},
			{"Muted restart", "n"},
			{"Original Rig restored", "q"},
		}
		if mode == "pack-failure" {
			steps = append(steps[:1], struct{ want, send string }{"Original Rig restored", "q"})
		}
		for _, step := range steps {
			for {
				select {
				case frame := <-screen:
					if !strings.Contains(frame, step.want) {
						continue
					}
				case err := <-done:
					t.Fatalf("before %s: %v", step.want, err)
				case <-ctx.Done():
					t.Fatalf("timeout waiting for %s", step.want)
				}
				break
			}
			if _, err := keys.WriteString(step.send); err != nil {
				t.Fatal(err)
			}
		}
		if err := <-done; err != nil || ctx.Err() != nil || attempts != 3 || !last.stopped.Load() {
			t.Fatalf("opens %d, err %v", attempts, err)
		}
		if report != "" {
			// The failed candidate open is followed by the Return Rig, so the
			// report must still be readable by its own summary command.
			var summary bytes.Buffer
			if err := compare.Summary(&summary, report); err != nil || !bytes.Contains(summary.Bytes(), []byte("result=open_error")) {
				t.Fatal(err, summary.String())
			}
			raw, err := os.ReadFile(report)
			if err != nil {
				t.Fatal(err)
			}
			var log libraryReport
			if err := json.Unmarshal(raw, &log); err != nil || len(log.Streams) != 3 {
				t.Fatal(err, string(raw))
			}
			failed := log.Streams[1]
			if failed.Started != 0 || failed.Fault == nil || failed.Fault.Kind != "open" || !failed.Restart || failed.RestartNS != 0 ||
				!log.Streams[0].Restart || log.Streams[0].RestartNS != 0 || log.Streams[2].Restart || log.Streams[2].Started == 0 {
				t.Fatal(string(raw))
			}
		}
		return
	}
	sequence := []string{"i\tf\rdv", "n", "q"}
	if live {
		sequence = []string{"ug\tf\rdv", "q"}
		if mode == "bypass" {
			sequence = []string{"ubgv", "q"}
		}
		if oversample {
			sequence = []string{"ugv", "q"}
		} // Keep the same resampling latency.
	}
	if mode == "failure" {
		sequence = sequence[:1]
	}
	const notice = "Switched, Muted / u Unmute"
	for i, key := range sequence {
		select {
		case frame := <-screen:
			if !live && strings.Contains(frame, notice) != (i > 0) {
				t.Fatalf("stream %d notice: %q", i, frame)
			}
			if !live && i > 0 {
				action := []string{"", "Preview", "Revert"}[i]
				if !strings.Contains(frame, "Muted") || !strings.Contains(frame, "Restarted  "+action) {
					t.Fatal(frame)
				}
			}
			if live && key == "q" && !bytes.Contains([]byte(frame), []byte("y Keep / n Revert")) {
				t.Fatalf("not preview %q", frame)
			}
			if mode == "restart" {
				key = "\x0f" + key // Ctrl+O on every stream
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
	if mode == "failure" {
		if !errors.Is(err, openErr) || starts != 1 || !last.stopped.Load() {
			t.Fatal(err, starts)
		}
		select {
		case frame := <-screen:
			if strings.Contains(frame, notice) {
				t.Fatal(frame)
			}
		default:
		}
		return
	}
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

	if cfg.Audio.MatchRigLevels {
		if db, ok := last.active.Load().RigTrimDB(); !ok || db >= 0 {
			t.Fatal("missing trim after switch", db)
		}
	}
	if mode == "restart" || mode == "live" || mode == "off" {
		catalog, err := library.ScanConfig(cfg)
		if err != nil {
			t.Fatal(err)
		}
		session := &library.Session{Catalog: catalog}
		session.RestoreSelection()
		if session.ActiveTab() != "nam" || len(session.Entries) != 1 || !session.Entries[0].Favorite || session.Entries[0].Recent != 1 {
			t.Fatalf("restored tab %q, entries %+v", session.ActiveTab(), session.Entries)
		}
	}
	if report == "" {
		return
	}
	raw, err := os.ReadFile(report)
	if err != nil || bytes.Contains(raw, []byte(dir)) || bytes.Contains(raw, []byte("amp.nam")) {
		t.Fatal("missing or identifying report", err)
	}
	var summary bytes.Buffer
	if err := compare.Summary(&summary, report); err != nil || bytes.Count(summary.Bytes(), []byte("non_transition")) != starts {
		t.Fatal(err, string(raw), summary.String())
	}
	if (mode == "4" || mode == "auto") && (!strings.Contains(summary.String(), "quality="+mode) || strings.Count(summary.String(), "NAM ") != starts) {
		t.Fatal(summary.String())
	}
	var log libraryReport
	if err := json.Unmarshal(raw, &log); err != nil || log.Version != 6 || log.Mode != "library" || len(log.Streams) != starts {
		t.Fatal(err, string(raw))
	}
	for i, s := range log.Streams {
		if mode == "restart" && (len(log.Timeline.Markers) != starts || log.Timeline.Markers[i].Stream != uint64(i+1)) {
			t.Fatal("missing marker after restart", log.Timeline.Markers)
		}
		if s.Started == 0 || s.Closed < s.Started || s.Restart != (i < starts-1) || i > 0 && s.Open < log.Streams[i-1].Closed || s.Fault != nil {
			t.Fatal(string(raw))
		}
		if s.Restart && (s.RestartNS <= 0 || s.RestartNS != log.Streams[i+1].Started-s.Closing) {
			t.Fatal("restart interval", string(raw))
		}
		if i == 0 || !live && i == 1 {
			if len(s.Switches) != 1 {
				t.Fatal(string(raw))
			}
			x := s.Switches[0]
			want := "stopped"
			if live {
				want = "fallback"
				if starts == 1 {
					want = "gapless"
				}
			}
			if mode == "bypass" && (x.Decision != "bypass" || x.Outcome != "fallback" || starts != 2 || x.Load.Count != 0) {
				t.Fatal(string(raw))
			}
			if !bytes.Contains(summary.Bytes(), []byte("outcome="+want+" preflight="+x.Decision)) || x.Outcome != want || x.Live != live || x.Requested < s.Started || want == "gapless" && (x.Load.Count == 0 || x.Applied != x.Load.End || x.FadeStart == 0 || x.Decision != "admitted") {
				t.Fatal(string(raw))
			}
			t.Logf("outcome=%s decision=%s abort=%s blocks=%d p99=%s max=%s over=%d restart=%s", x.Outcome, x.Decision, x.Abort, x.Load.Count, x.Load.P99, x.Load.Max, x.Load.Over, s.RestartNS)
		}
	}
}
