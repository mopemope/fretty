//go:build cgo

package audio

import (
	"bytes"
	"context"
	"errors"
	"io"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	compare "github.com/mopemope/fretty/internal/diagnostics"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestDiagnosticsClock(t *testing.T) {
	d := newDiagnostics(config.Config{}, false)
	r, _ := newBypassRoute(1, 0, 256)
	var now time.Duration
	var elapsed time.Duration
	d.now = func() time.Duration { v := now; now += elapsed; return v }
	cb := r.callbacks(d)
	block := func(start, duration time.Duration, n uint32) {
		now, elapsed = start, duration
		cb.Data(make([]byte, 8*n), make([]byte, 4*n), n)
	}
	block(0, 1000000, 48)
	if d.IntervalMax != 0 || d.GoOver != 0 {
		t.Fatal("initial block or equality counted")
	}
	r.active.Load().SetMuted(false)
	block(1000000, 20833, 1)
	r.active.Load().SetMuted(true)
	block(1020834, 354167, 17)
	block(2000000, 3000000, 0)
	block(8000000, 100, 1)
	if d.Count != 4 || d.Min != 1 || d.Max != 48 || d.GoMax != 1000000 || d.IntervalMax != 1000000 || d.GoOver != 1 || d.IntervalOver != 1 ||
		!slices.Equal(d.Mute, []event{{0, "mute"}, {1000000, "unmute"}, {1020834, "mute"}}) ||
		!slices.Equal(d.Events, []event{{1020834, "interval_over_budget"}, {1375001, "go_over_budget"}, {2000000, "zero_frames"}}) {
		t.Fatalf("%+v", d.summary())
	}
	out := pcm(1, 1)
	now, elapsed = 9000000, 1
	cb.Data(out, nil, 1)
	cb.Stop()
	d.afterStop()
	if !bytes.Equal(out, pcm(0, 0)) || d.Count != 4 || *d.summary().FirstError != (event{9000001, "buffer"}) {
		t.Fatal(d.summary())
	}
}

func TestDiagnosticsStopAndMuteSnapshot(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 256)
	d := newDiagnostics(config.Config{}, false)
	var calls int
	d.now = func() time.Duration {
		calls++
		if calls == 2 {
			// The control changes between processing and aggregation.
			r.active.Load().SetMuted(false)
		}
		return time.Duration(calls)
	}
	cb := r.callbacks(d)
	out := pcm(1, 1)
	cb.Data(out, pcm(.5), 1)
	if !bytes.Equal(out, pcm(0, 0)) || !slices.Equal(d.Mute, []event{{1, "mute"}}) {
		t.Fatal(out, d.Mute)
	}
	cb.Stop()
	cb.Data(out, pcm(.5), 1)
	d.afterStop()
	if d.fault != (event{3, "stopped"}) || d.Count != 1 || !bytes.Equal(out, pcm(0, 0)) {
		t.Fatal(d.summary(), out)
	}
}

func TestDiagnosticsCapacity(t *testing.T) {
	d := newDiagnostics(config.Config{}, true)
	for i := range 100 {
		start := time.Duration(i) * time.Millisecond
		duration := 11 * time.Microsecond
		if i == 99 {
			duration = time.Second
		}
		d.record(start, start+duration, 48, true, fadeObservation{}, -1, -1)
	}
	if d.summary().GoP99 != 20000 || d.GoMax != time.Second {
		t.Fatal(d.summary())
	}
	d = newDiagnostics(config.Config{}, false)
	for i := range 1100 {
		start := time.Duration(i) * time.Millisecond
		d.record(start, start+time.Millisecond, 1, i%2 == 0, fadeObservation{}, -1, -1)
	}
	if d.Count != 1100 || d.Dropped != 2199-1024 || d.MuteDropped != 1100-256 || len(d.Mute) != 256 || len(d.Events) != 1024 {
		t.Fatal(d.Count, d.Dropped, d.MuteDropped)
	}
}

func TestDiagnosticsNAM(t *testing.T) {
	d := newDiagnostics(config.Config{}, false)
	off, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	on, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	data := on.callbacks(d).Data
	a, b := make([]byte, 16), make([]byte, 16)
	for i, x := range []float32{.25, .25, .25, math.MaxFloat32, .25} {
		muted := i%2 == 0 && i < 3
		off.active.Load().SetMuted(muted)
		on.active.Load().SetMuted(muted)
		in := pcm(.125, x)
		off.data(a, in, 2)
		data(b, in, 2)
		want := make([]byte, 16)
		if i == 1 {
			want = pcm(.25, .25, .5, .5)
		}
		if !bytes.Equal(a, b) || !bytes.Equal(b, want) {
			t.Fatalf("block %d: %x %x", i, a, b)
		}
	}
	if d.Count != 3 || d.fault.Kind != "inference" {
		t.Fatal(d.summary())
	}
}

type stalledFile struct{ release chan struct{} }

func (f stalledFile) Write(b []byte) (int, error) { return 0, io.ErrShortWrite }
func (f stalledFile) Close() error                { <-f.release; return nil }

func TestDiagnosticsWrite(t *testing.T) {
	d := newDiagnostics(config.Config{}, false)
	f := stalledFile{make(chan struct{})}
	err := d.finish(f, 10*time.Millisecond)
	close(f.release)
	if err == nil || errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
	if err := d.finish(f, time.Second); !errors.Is(err, io.ErrShortWrite) {
		t.Fatal(err)
	}
}

func TestDiagnosticsAllocs(t *testing.T) {
	r, err := newNAMRoute(2, 0, 256, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	data := r.callbacks(newDiagnostics(config.Config{}, false)).Data
	in, out := make([]byte, 2048), make([]byte, 2048)
	muted := false
	if n := testing.AllocsPerRun(100, func() {
		r.active.Load().SetMuted(muted)
		muted = !muted
		data(out, in, 256)
	}); n != 0 || r.fault.Load() != 0 {
		t.Fatal(n, r.fault.Load())
	}
}

func BenchmarkDiagnostics(b *testing.B) {
	for _, mode := range []string{"bypass", "nam"} {
		for _, state := range []string{"off", "on"} {
			b.Run(mode+"/"+state, func(b *testing.B) {
				r, err := newBypassRoute(2, 0, 256)
				if mode == "nam" {
					r, err = newNAMRoute(2, 0, 256, syntheticNAM(b))
				}
				if err != nil {
					b.Fatal(err)
				}
				var d *diagnostics
				if state == "on" {
					d = newDiagnostics(config.Config{}, false)
				}
				data := r.callbacks(d).Data
				r.active.Load().SetMuted(false)
				in, out := bytes.Repeat(pcm(.25, -.5), 256), make([]byte, 2048)
				b.ReportAllocs()
				for b.Loop() {
					data(out, in, 256)
				}
				if r.fault.Load() != 0 || d != nil && d.Count != uint64(b.N) {
					b.Fatal("invalid measurement")
				}
			})
		}
	}
}

func TestTunerDiagnostics(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		r, err := newNAMRoute(2, 1, 256, []byte(doubleGainModel))
		if err != nil {
			t.Fatal(err)
		}
		a := &analysis{}
		r.analysis = a
		var d *diagnostics
		if enabled {
			d = newDiagnostics(config.Config{}, true)
		}
		cb := r.callbacks(d)
		r.active.Load().SetGains(-20, 0)
		r.active.Load().ToggleTuner()
		in := bytes.Repeat(pcm(-1, .5), 256)
		out := make([]byte, 256*8)
		cb.Data(out, in, 256)
		if !bytes.Equal(out, make([]byte, len(out))) {
			t.Fatal("mute")
		}
		r.active.Load().SetMuted(false)
		dry := bytes.Repeat(pcm(.05, .05), 256)
		if n := testing.AllocsPerRun(100, func() { cb.Data(out, in, 256) }); n != 0 || a.write.Load() != 102 {
			t.Fatal(n, a.write.Load())
		}
		if !bytes.Equal(out, dry) || a.slots[101].samples[255] != .5 {
			t.Fatal("dry or PRE")
		}
		r.active.Load().SetGains(0, 0)
		cb.Data(out[:8], pcm(0, math.MaxFloat32), 1)
		cb.Stop()
		if r.fault.Load() != faultInference || a.write.Load() != 102 || !bytes.Equal(out[:8], pcm(0, 0)) {
			t.Fatal("fault")
		}
		if enabled && (d.Count != 102 || d.fault.Kind != "inference") {
			t.Fatal(d.summary())
		}
	}
}

// Exercise the production fixed writer, including failures outside Data.
func TestDiagnosticsCompareFixed(t *testing.T) {
	dir := t.TempDir()
	var paths []string
	kinds := []string{"model", "open", "buffer", "inference", "stopped", "close"}
	for _, kind := range kinds {
		d := newDiagnostics(config.Config{Audio: config.Audio{BlockFrames: 256}}, true)
		if kind != "model" && kind != "open" {
			d.record(0, 0, 17, true, fadeObservation{}, -1, -1)
			d.record(time.Millisecond, 2*time.Millisecond, 17, false, fadeObservation{}, -1, -1)
		}
		d.fail(kind, 3*time.Millisecond)
		f, err := os.CreateTemp(dir, "report")
		if err != nil {
			t.Fatal(err)
		}
		paths = append(paths, f.Name())
		if err := d.finish(f, 2*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	var buf strings.Builder
	if err := compare.Compare(&buf, paths); err != nil {
		t.Fatal(err)
	}
	for i, line := range strings.Split(strings.TrimSpace(buf.String()), "\n")[1:] {
		if !strings.Contains(line, kinds[i]+"@3.000") {
			t.Fatal(line)
		}
	}
	if strings.Count(buf.String(), "@3.000") != len(kinds) {
		t.Fatal(buf.String())
	}
}

// Exercise the actual writers together; a hand-edited v1 fixture cannot
// catch a Rig session accidentally being tagged as a NAM or bypass session.
func TestDiagnosticsCompareRig(t *testing.T) {
	rig := testRig(t, 1, 1)
	dir := t.TempDir()
	var paths []string
	for _, p := range []config.Preset{{ModelFile: rig.Blocks[0].File}, {Rig: &rig}} {
		cfg := config.Config{Audio: config.Audio{BlockFrames: 128}, Preset: p}
		d := newDiagnostics(cfg, true)
		if _, err := prepareFixed(t.Context(), cfg, d, nil); err != nil {
			t.Fatal(err)
		}
		d.record(0, time.Microsecond, 128, false, fadeObservation{}, -1, -1)
		f, err := os.CreateTemp(dir, "report")
		if err != nil {
			t.Fatal(err)
		}
		if err := d.finish(f, 2*time.Second); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, f.Name())
	}
	var out strings.Builder
	if err := compare.Compare(&out, paths); err != nil {
		t.Fatal(err)
	}
	rows := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(rows) != 3 || !strings.HasPrefix(rows[1], "tui/nam ") || !strings.HasPrefix(rows[2], "tui/rig ") {
		t.Fatalf("expected NAM then Rig:\n%s", out.String())
	}
}

func TestDiagnosticsCompareOversampling(t *testing.T) {
	rig := testRig(t, 1, 1)
	ir := dsp.Rig{Blocks: rig.Blocks[1:]}
	nam := config.Preset{ModelFile: rig.Blocks[0].File}
	for _, tc := range []struct {
		name    string
		preset  config.Preset
		request string
		result  admission
		want    string
	}{
		{"default", nam, "", unassessed, "1x→1x"},
		{"high", nam, "4", admitted, "4x→4x"},
		{"high fallback", nam, "4", overBudget, "4x→1x/over_budget"},
		{"auto", nam, "auto", admitted, "Auto→4x"},
		{"lower", nam, "auto", admitted, "Auto→2x/over_budget"},
		{"fallback", nam, "auto", overBudget, "Auto→1x/over_budget"},
		{"single", nam, "2", admitted, "2x→2x"},
		{"rig", config.Preset{Rig: &rig}, "2", admitted, "2x→2x"},
		{"budget", nam, "2", overBudget, "2x→1x/over_budget"},
		{"unknown", config.Preset{Rig: &rig}, "2", unassessed, "2x→1x/unassessed"},
		{"ir", config.Preset{Rig: &ir}, "2", unassessed, "2x→—/no_nam"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := config.Config{Preset: tc.preset, Oversample: tc.request, Audio: config.Audio{SampleRateHz: 48000, BlockFrames: 128}}
			d := newDiagnostics(cfg, true)
			m, err := prepareFixed(t.Context(), cfg, d, func(_ context.Context, probe *dsp.Mono, _ config.Audio) (admission, error) {
				if tc.name == "lower" && probe.OversampleFactor() == 4 {
					return overBudget, nil
				}
				if tc.request == "" || tc.preset.Rig == &ir {
					t.Fatal("unexpected budget check")
				}
				return tc.result, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			if tc.preset.Rig == &ir && m.QualityRequest() != "" {
				t.Fatal("IR-only Rig advertised NAM processing")
			}
			if (m.OversampleDelay() > 0) != (tc.result == admitted) {
				t.Fatal("wrong playback topology")
			}
			nullDiagnostic(t, cfg.Audio, m, d)
			f, err := os.CreateTemp(t.TempDir(), "report")
			if err != nil {
				t.Fatal(err)
			}
			if err := d.finish(f, 2*time.Second); err != nil {
				t.Fatal(err)
			}
			var out strings.Builder
			if err := compare.Compare(&out, []string{"../diagnostics/testdata/v1.json", f.Name()}); err != nil || !strings.Contains(out.String(), tc.want+" ") {
				t.Fatal(err, out.String())
			}
		})
	}
}

func nullDiagnostic(t *testing.T, a config.Audio, m *dsp.Mono, d *diagnostics) {
	t.Helper()
	r, err := newRoute(2, 0, a.BlockFrames, m)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &stream{ctx: ctx, route: r, diagnostics: d}
	defer func() {
		if err := s.close(); err != nil {
			t.Error(err)
		}
	}()
	s.dev, err = malgo.InitDevice(ctx.Context, duplex(a, new(malgo.DeviceID), new(malgo.DeviceID), 2), r.callbacks(d))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.dev.Start(); err != nil {
		t.Fatal(err)
	}
	s.started = true
	deadline := time.Now().Add(2 * time.Second)
	for d.published.Load() == 0 {
		if time.Now().After(deadline) {
			t.Fatal("no callback")
		}
		time.Sleep(time.Millisecond)
	}
}

func TestDiagnosticsCompareModelFailure(t *testing.T) {
	path := t.TempDir() + "/report"
	cfg := config.Config{Preset: config.Preset{ModelFile: path + ".missing"}, Oversample: "2", Audio: config.Audio{SampleRateHz: 48000, BlockFrames: 128}}
	if err := runWith(t.Context(), cfg, nil, io.Discard, false, path, nil, nil); err == nil {
		t.Fatal("missing model")
	}
	var out strings.Builder
	if err := compare.Compare(&out, []string{path}); err != nil || !strings.Contains(out.String(), "model@") || !strings.Contains(out.String(), "2x→— ") {
		t.Fatal(err, out.String())
	}
}

func TestDiagnosticsCompareIRStartup(t *testing.T) {
	rig := testRig(t, 1, 1)
	rig.Blocks = rig.Blocks[1:]
	cfg := config.Config{Preset: config.Preset{Rig: &rig}, Oversample: "2", Audio: config.Audio{SampleRateHz: 48000, BlockFrames: 128}}
	path := t.TempDir() + "/report"
	stop := errors.New("stop before opening device")
	start := func(config.Audio, *dsp.Mono, io.Writer, *diagnostics, riffSource, *analysis, *recorder) (*stream, error) {
		return nil, stop
	}
	err := runWith(t.Context(), cfg, nil, io.Discard, false, path, nil, start)
	if !errors.Is(err, stop) || !strings.Contains(err.Error(), "No NAM") || strings.Contains(err.Error(), "NAM 1x") {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := compare.Compare(&out, []string{path}); err != nil || !strings.Contains(out.String(), "2x→—/no_nam") || !strings.Contains(out.String(), "open@") {
		t.Fatal(err, out.String())
	}
}

func TestDiagnosticsCompareThread(t *testing.T) {
	d := newDiagnostics(config.Config{Audio: config.Audio{BlockFrames: 256}}, true)
	r, _ := newBypassRoute(1, 0, 256)
	r.active.Load().SetMuted(false)
	cb := r.callbacks(d).Data
	in, out := make([]byte, 1024), make([]byte, 2048)
	var wall, cpu time.Duration
	d.now = func() time.Duration { wall += 6 * time.Millisecond; return wall }
	d.cpu = func() time.Duration { cpu += time.Millisecond; return cpu }
	cb(out, in, 256)
	d.cpu = func() time.Duration { return -1 }
	cb(out, in, 256)
	if d.Thread.Samples != 1 || d.Thread.OverHalf != 1 || d.Thread.LowCPUOver != 1 || d.Thread.Peak.CPU != time.Millisecond || d.GoOver != 2 {
		t.Fatal(d.Thread)
	}
	f, err := os.CreateTemp(t.TempDir(), "thread")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.finish(f, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	var buf strings.Builder
	if err := compare.Compare(&buf, []string{f.Name(), f.Name()}); err != nil || !strings.Contains(strings.Join(strings.Fields(buf.String()), " "), "1 1 1 1.000 5.000") {
		t.Fatal(err, buf.String())
	}
	var load threadLoad
	sample := sampleThread(1, 51, 101, 100)
	load.observe(&sample, 0)
	if load.LowCPUOver != 0 {
		t.Fatal("half period counted")
	}
	sample = sampleThread(1, 2, 102, 100)
	load.observe(&sample, 101)
	sample = sampleThread(2, 1, 103, 100)
	load.observe(&sample, 102)
	if load.Peak != (peakThread{}) || load.Samples != 2 || load.LowCPUOver != 1 {
		t.Fatal(load)
	}
}

func TestDiagnosticsCompareCalibrationFailure(t *testing.T) {
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	noOpen := func(config.Audio, *dsp.Mono, io.Writer, *diagnostics, riffSource, *analysis, *recorder) (*stream, error) {
		t.Fatal("opened stream despite missing calibration")
		return nil, nil
	}
	var paths []string
	for _, irOnly := range []bool{false, true} {
		rig := testRig(t, 1, 1)
		if irOnly {
			rig.Blocks = rig.Blocks[1:]
		}
		cfg := config.Config{
			Preset: config.Preset{Rig: &rig},
			Audio: config.Audio{BlockFrames: 128, SampleRateHz: 48000,
				MatchRigLevels: true, RigLevelDI: t.TempDir() + "/missing.wav"},
		}
		path := t.TempDir() + "/report.json"
		err := runWith(t.Context(), cfg, nil, io.Discard, true, path, nil, noOpen)
		if err == nil || !strings.Contains(err.Error(), "missing.wav") {
			t.Fatalf("expected calibration error, got %v", err)
		}
		paths = append(paths, path)
	}
	var buf strings.Builder
	if err := compare.Compare(&buf, paths); err != nil {
		t.Fatal(err)
	}
	if strings.Count(buf.String(), "model@") != len(paths) {
		t.Fatal(buf.String())
	}
}
