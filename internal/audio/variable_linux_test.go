//go:build cgo

package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	reader "github.com/mopemope/fretty/internal/diagnostics"
	"github.com/mopemope/fretty/internal/dsp"
)

func TestVariableDiagnosticsP99(t *testing.T) {
	t.Setenv("FRETTY_VARIABLE_CALLBACK", "1")
	for _, typical := range []time.Duration{21 * time.Millisecond, budget(reader.MaxVariableFrames)} {
		d := newDiagnostics(config.Config{}, false)
		r, _ := newBypassRoute(1, 0, 64)
		r.configureVariable(&malgo.DeviceConfig{}, d)
		const spike = 100 * time.Millisecond
		for i := range 100 {
			start := time.Duration(i) * budget(reader.MaxVariableFrames)
			elapsed := typical
			if i == 99 {
				elapsed = spike
			}
			d.record(start, start+elapsed, reader.MaxVariableFrames, false, fadeObservation{}, -1, -1)
		}
		report := d.summary()
		state := report.States.Unmuted
		if report.GoMax != spike || state.Max != spike || report.GoOver != 1 || state.Over != 1 {
			t.Fatal("lost single overrun")
		}
		for _, got := range []time.Duration{report.GoP99, state.P99} {
			if got < typical || got-typical >= bucketWidth {
				t.Fatalf("p99=%v for 99 callbacks of %v and one spike", got, typical)
			}
		}
	}
}

func TestVariableDiagnostics(t *testing.T) {
	var p periods
	p.observe("[PulseAudio] Capture actual attr: maxlength=8192, tlength=-1, prebuf=-1, minreq=-1, fragsize=512; periodSizeInFrames=64\n")
	p.observe("[PulseAudio] Playback actual attr: maxlength=12288, tlength=6144, prebuf=4096, minreq=2048, fragsize=-1; internalPeriodSizeInFrames=768\n")
	if p.capture.Load() != 64 || p.playback.Load() != 768 || p.input.Load() == nil || p.output.Load() == nil {
		t.Fatal("missing period or attributes")
	}
	for _, bad := range []string{"maxlength=2, tlength=1, prebuf=2, minreq=3", "maxlength=2, tlength=1, prebuf=2, minreq=3, fragsize=4 extra", "maxlength=2, tlength=1, prebuf=2, prebuf=3, fragsize=4"} {
		if parseAttributes(bad) != nil {
			t.Fatal(bad)
		}
	}
	t.Setenv("FRETTY_VARIABLE_CALLBACK", "1")
	d := newDiagnostics(config.Config{Audio: config.Audio{BlockFrames: 64}}, false)
	d.CaptureBytes, d.PlaybackBytes = p.input.Load(), p.output.Load()
	d.InputPeriod, d.OutputPeriod = periodValue(p.capture.Load()), periodValue(p.playback.Load())
	r, _ := newBypassRoute(2, 0, 64)
	var cfg malgo.DeviceConfig
	r.configureVariable(&cfg, d)
	if cfg.NoFixedSizedCallback != 1 || !d.Variable {
		t.Fatal("variable trial disabled")
	}
	var now time.Duration
	d.now = func() time.Duration { old := now; now += 17 * time.Millisecond; return old }
	d.cpu = func() time.Duration { return -1 }
	data := r.callbacks(d).Data
	for _, n := range []uint32{768, 17} {
		data(make([]byte, 8*n), make([]byte, 8*n), n)
	}
	if d.Count != 2 || d.GoOver != 2 || d.Min != 17 || d.Max != 768 {
		t.Fatal("expected timings for complete callbacks")
	}
	f, err := os.CreateTemp(t.TempDir(), "report")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.finish(f, time.Second); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := reader.Summary(&out, f.Name()); err != nil {
		t.Fatal(err)
	}
	if err := reader.Compare(&out, []string{f.Name(), f.Name()}); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"line/bypass variable source=input", "input/variable", "17-768", "IN=64 OUT=768", "Pulse IN bytes maxlength=8192 tlength=—", "fragsize=512", "Pulse OUT bytes maxlength=12288 tlength=6144", "recent=2"} {
		if !strings.Contains(out.String(), s) {
			t.Fatalf("missing %s in %s", s, out.String())
		}
	}
	raw, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range [][2]string{{"variable_callback\":true", "variable_callback\":false"}, {"\"line\"", "\"tui\""}, {"\"maxlength\":8192", "\"maxlength\":null"}, {"\"maxlength\":8192", "\"maxlength\":1,\"maxlength\":2"}} {
		bad := bytes.Replace(raw, []byte(pair[0]), []byte(pair[1]), 1)
		if err := os.WriteFile(f.Name(), bad, 0600); err != nil {
			t.Fatal(err)
		}
		if reader.Summary(&out, f.Name()) == nil {
			t.Fatal("accepted", pair)
		}
	}
}

func TestVariableOversampledRig(t *testing.T) {
	t.Setenv("FRETTY_VARIABLE_CALLBACK", "1")
	spec := testRig(t, 1024, 1)
	spec.FX.Delay = dsp.Delay{Enabled: true, KeepDry: true, TimeMS: 10, Feedback: .3, Mix: .25, Damping: 45}
	for _, factor := range []int{2, 4} {
		build := func(variable bool) *route {
			m, err := new(dsp.RigBuilder).PrepareFactor(spec, factor)
			if err != nil {
				t.Fatal(err)
			}
			r, err := newRoute(2, 0, 128, m)
			if err != nil {
				t.Fatal(err)
			}
			if variable {
				r.configureVariable(&malgo.DeviceConfig{}, newDiagnostics(config.Config{Audio: config.Audio{BlockFrames: 128}}, false))
			}
			m.SetMuted(false)
			return r
		}
		a, b := build(true), build(false)
		for _, n := range []int{1, 128, 513, 2048, 17, 768} {
			in := bytes.Repeat(pcm(.25, 1), n)
			got, want := make([]byte, len(in)), make([]byte, len(in))
			a.data(got, in, uint32(n))
			for i := 0; i < n; i += 128 {
				end := min(n, i+128)
				b.data(want[i*8:end*8], in[i*8:end*8], uint32(end-i))
			}
			if a.halted() || b.halted() || !bytes.Equal(got, want) {
				t.Fatalf("%dx mismatch at %d", factor, n)
			}
		}
	}
}

func TestVariableRoute(t *testing.T) {
	t.Setenv("FRETTY_VARIABLE_CALLBACK", "1")
	cfg := config.Config{Audio: config.Audio{BlockFrames: 64}}
	for _, d := range []*diagnostics{nil, newDiagnostics(cfg, true), newLibraryReport(cfg).stream(cfg), newDiagnostics(config.Config{Riff: true}, false)} {
		r, _ := newBypassRoute(1, 0, 64)
		var dc malgo.DeviceConfig
		r.configureVariable(&dc, d)
		if dc.NoFixedSizedCallback != 0 || len(r.scratch) != 64 {
			t.Fatal("changed fixed route")
		}
	}
	create := func(data []byte) *route {
		r, err := newNAMRoute(2, 0, 64, data)
		if err != nil {
			t.Fatal(err)
		}
		r.configureVariable(&malgo.DeviceConfig{}, newDiagnostics(cfg, false))
		return r
	}
	a := create(syntheticNAM(t))
	b, err := newNAMRoute(2, 0, 64, syntheticNAM(t))
	if err != nil {
		t.Fatal(err)
	}
	a.configureRoom(20)
	b.configureRoom(20)
	for j, n := range []int{768, 1, 127, 513, 2048, 33, 1025} {
		for _, r := range []*route{a, b} {
			if j > 0 {
				r.active.Load().SetMuted(j == 5)
			}
		}
		in := bytes.Repeat(pcm(.2, -.9), n)
		got, want := make([]byte, n*8), make([]byte, n*8)
		a.data(got, in, uint32(n))
		for i := 0; i < n; i += 64 {
			end := min(n, i+64)
			b.data(want[i*8:end*8], in[i*8:end*8], uint32(end-i))
		}
		if !bytes.Equal(got, want) || a.halted() || b.halted() || a.active.Load().TakePeaks() != b.active.Load().TakePeaks() {
			t.Fatalf("wave or meter mismatch at %d", n)
		}
	}
	in, out := bytes.Repeat(pcm(.25, 1), 768), make([]byte, 768*8)
	if n := testing.AllocsPerRun(100, func() { a.data(out, in, 768) }); n != 0 || a.halted() {
		t.Fatalf("allocs=%v fault=%v", n, a.fault.Load())
	}
	for _, n := range []int{768, reader.MaxVariableFrames + 1} {
		r := create([]byte(doubleGainModel))
		r.active.Load().SetMuted(false)
		in, out := bytes.Repeat(pcm(.25, 1), n), bytes.Repeat(pcm(1, 1), n)
		binary.NativeEndian.PutUint32(in[700*8:], math.Float32bits(math.MaxFloat32))
		want := faultInference
		if n > reader.MaxVariableFrames {
			want = faultBuffer
		}
		r.data(out, in, uint32(n))
		if r.fault.Load() != want || !bytes.Equal(out, make([]byte, len(out))) || r.active.Load().TakePeaks().Output != 0 {
			t.Fatal("partial output or fault", n)
		}
	}
}
