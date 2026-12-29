//go:build cgo

package audio

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mopemope/fretty/internal/config"
	reader "github.com/mopemope/fretty/internal/diagnostics"
)

func TestDiagnosticsStateSummary(t *testing.T) {
	cfg := config.Config{Audio: config.Audio{BlockFrames: 128}}
	d := newDiagnostics(cfg, false)
	r, _ := newBypassRoute(1, 0, 128)
	var now, elapsed time.Duration
	d.now = func() time.Duration { v := now; now += elapsed; return v }
	d.cpu = func() time.Duration { return -1 }
	data := r.callbacks(d).Data
	block := func(start, duration time.Duration, n uint32) {
		now, elapsed = start, duration
		data(make([]byte, 8*n), make([]byte, 4*n), n)
	}
	block(0, time.Millisecond, 48) // exactly the budget
	r.active.Load().SetMuted(false)
	block(time.Millisecond, 2*time.Millisecond, 48)
	r.active.Load().SetMuted(true)
	block(4*time.Millisecond, time.Microsecond, 1) // gap measured against 48
	block(5*time.Millisecond, 0, 0)
	block(20*time.Millisecond, 5*time.Microsecond, 1) // no gap across a zero
	f, err := os.CreateTemp(t.TempDir(), "report")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.finish(f, time.Second); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := reader.Summary(&buf, f.Name()); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(buf.String()), " ")
	for _, want := range []string{"v5 line/bypass", "steady_muted 3 1-48 0.335 1.000 1.000 0 3.000 1", "steady_unmuted 1 48-48 2.000 2.000 2.000 1 1.000 0", "recent=2", "markers=0"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in %s", want, got)
		}
	}
}

func TestDiagnosticsHistory(t *testing.T) {
	const ms = time.Millisecond
	cfg := config.Config{Audio: config.Audio{BlockFrames: 64}}
	d := newDiagnostics(cfg, false)
	var now time.Duration
	d.now = func() time.Duration { return now }
	for i := range 1100 {
		now = time.Duration(i)*3*ms + 2*ms
		d.record(now-2*ms, now, 48, i%2 == 0, fadeObservation{}, 0, ms/2)
		d.mark()
	}
	dir := t.TempDir()
	f, err := os.CreateTemp(dir, "report")
	if err != nil {
		t.Fatal(err)
	}
	if err := d.finish(f, time.Second); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	var report diagnosticReport
	if err := json.Unmarshal(raw, &report); err != nil {
		t.Fatal(err)
	}
	h := report.Timeline
	if len(h.Recent) != 64 || len(h.Markers) != 64 || h.Overwritten != 1036 || h.MarkersOverwritten != 1036 ||
		report.Dropped != 2199-1024 || report.MuteDropped != 1100-256 {
		t.Fatal("unexpected history lengths or loss counts")
	}
	for i, e := range h.Recent {
		if e.At != time.Duration(1036+i)*3*ms || e.CPU != ms/2 || e.Between != ms || e.Interval != 3*ms ||
			h.Markers[i].At != e.At+2*ms || e.Muted != (i%2 == 0) {
			t.Fatal(i, e, h.Markers[i])
		}
	}
	again, err := json.Marshal(report)
	if err != nil || !bytes.Equal(bytes.TrimSpace(raw), again) {
		t.Fatal("re-encoding reordered the timeline", err)
	}
	nodes := filepath.Join(dir, "nodes.json")
	if err := os.WriteFile(nodes, []byte(`[{"node":1,"at_ms":0,"err":1},{"node":1,"at_ms":3110,"err":2},{"node":1,"at_ms":3299,"err":5}]`), 0600); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := reader.SummaryWithNodes(&b, f.Name(), nodes); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(b.String()), " ")
	for _, want := range []string{"recent=64 overwritten=1036 markers=64 markers_overwritten=1036", "3297.000 1 steady_unmuted 48 2.000 0.500 1.500 48 3.000 1.000", "1 0.000 3110.000 1 — —", "1 3110.000 3299.000 3 63 63"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q", want)
		}
	}
	b.Reset()
	if err := reader.SummaryWindow(&b, f.Name(), nodes, 2); err != nil {
		t.Fatal(err)
	}
	if strings.Count(b.String(), "processing_overrun") != 64 || strings.Count(b.String(), "long_interval") != 64 || !strings.Contains(b.String(), "node=1 (3110.000, 3299.000] ms ERR_delta=3") {
		t.Fatal("expected one retained incident per marker and aligned node interval")
	}
	b.Reset()
	if err := reader.Compare(&b, []string{"../diagnostics/testdata/v1.json", f.Name()}); err != nil ||
		!strings.Contains(strings.Join(strings.Fields(b.String()), " "), "input 550 550 2.000 2.000 550 550") {
		t.Fatal(err, b.String())
	}
}

func TestDiagnosticsConcurrentMarkers(t *testing.T) {
	d := newDiagnostics(config.Config{}, true)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 1000 {
			d.mark()
		}
	}()
	block := func() {
		start := d.previous + 3*time.Millisecond
		d.record(start, start+2*time.Millisecond, 48, false, fadeObservation{}, -1, -1)
	}
	for range 1000 {
		block()
	}
	<-done
	if d.Timeline.Overwritten != 936 || d.Timeline.MarkersOverwritten != 936 {
		t.Fatal("lost history")
	}
	if n := testing.AllocsPerRun(100, block); n != 0 {
		t.Fatalf("full history allocs %v", n)
	}
}

func TestDiagnosticsLineMarker(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 128)
	d := newDiagnostics(config.Config{}, false)
	r.mark = func() {
		if r.active.Load().Muted() {
			t.Fatal("mark changed playback")
		}
		d.mark()
	}
	if err := control(t.Context(), r, strings.NewReader("unmute\nmark\nmark\nquit\n"), io.Discard, ""); err != nil || len(d.Timeline.Markers) != 2 || !r.active.Load().Muted() {
		t.Fatal(err, d.Timeline.Markers)
	}
}

func TestDiagnosticsRestartTimeline(t *testing.T) {
	cfg := config.Config{Audio: config.Audio{BlockFrames: 64}}
	l := newLibraryReport(cfg)
	for i := range 65 {
		d := l.stream(cfg)
		start := time.Duration(i+1) * time.Second
		d.now = func() time.Duration { return start + 4*time.Millisecond }
		if i == 1 {
			d.PlaybackBytes = &reader.BufferAttributes{TLength: 6144}
		}
		d.live.Open, d.live.Started, d.live.Closing = start, start+1, start+3*time.Millisecond
		d.record(start, start+2*time.Millisecond, 48, true, fadeObservation{}, -1, -1)
		d.mark()
		l.finishStream(d, i < 64)
		if d.live.States.Muted.GapMax != 0 || d.live.States.Muted.GapOver != 0 {
			t.Fatal("first block measured against previous stream")
		}
	}
	f, err := os.CreateTemp(t.TempDir(), "session")
	if err != nil {
		t.Fatal(err)
	}
	if err := writeDiagnostics(f, time.Second, l); err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if err := reader.Summary(&b, f.Name()); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(b.String()), " ")
	if strings.Count(got, "processing_overrun") != 64 || strings.Contains(got, "1004.000 ms before") {
		t.Fatal("marker crossed a stream restart")
	}
	for _, want := range []string{"Pulse OUT bytes maxlength=0 tlength=6144", "streams=64 streams_dropped=1", "recent=64 overwritten=1 markers=64 markers_overwritten=1", "65000.000 65 steady_muted 48 2.000 — — — — —", "heard_ms=65004.000 stream=65"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q", want)
		}
	}
}

func TestDiagnosticsRejectMalformedDetails(t *testing.T) {
	cfg := config.Config{Audio: config.Audio{BlockFrames: 64}}
	for _, lib := range []bool{false, true} {
		d := newDiagnostics(cfg, false)
		l := newLibraryReport(cfg)
		if lib {
			d = l.stream(cfg)
		}
		d.now = func() time.Duration { return 3 * time.Millisecond }
		d.record(0, 2*time.Millisecond, 48, true, fadeObservation{}, -1, -1)
		d.mark()
		var report any
		if lib {
			l.finishStream(d, false)
			report = l
		} else {
			d.Timeline.End = d.now()
			report = d.summary()
		}
		raw, err := json.Marshal(report)
		if err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(t.TempDir(), "report")
		for _, change := range [][2]string{
			{"", ""},
			{`"states":`, `"other":`},
			{`"steady_muted":`, `"steady_muted":null,"steady_muted":`},
			{`"timeline":`, `"timeline":null,"timeline":`},
			{`"end_ns":3000000`, `"end_ns":2000000`},
			{`"stream":1`, `"stream":0`},
			{`"muted":true`, `"muted":false`},
			{`"cpu_ns":-1`, `"cpu_ns":2000001`},
			{`"recent_overwritten":0`, `"recent_overwritten":1`},
			{`"transition":false`, `"transition":true`},
			{`"callbacks":1`, `"callbacks":2`},
		} {
			updated := strings.Replace(string(raw), change[0], change[1], 1)
			if err := os.WriteFile(path, []byte(updated), 0600); err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			bad := change[0] != ""
			if err := reader.Summary(&b, path); (err != nil) != bad || (b.Len() == 0) != bad {
				t.Fatal(lib, change, err, b.Len())
			}
		}
	}
}

func TestDiagnosticsLateStartThreshold(t *testing.T) {
	d := newDiagnostics(config.Config{}, false)
	const ms = time.Millisecond
	d.record(0, ms/2, 48, true, fadeObservation{}, -1, -1)
	d.record(2*ms-1, 2*ms, 48, false, fadeObservation{}, -1, -1)
	d.record(4*ms-1, 4*ms, 1, true, fadeObservation{}, -1, -1)
	h := d.Timeline.Recent
	if d.IntervalOver != 2 || d.GoOver != 0 || len(h) != 1 || h[0].Interval != 2*ms ||
		h[0].Between != 2*ms-1 || h[0].Previous != 48 || h[0].Frames != 1 || !h[0].Muted || h[0].CPU != -1 {
		t.Fatal(d.IntervalOver, d.GoOver, h)
	}
}

func TestDiagnosticsCaptureEndsAtTeardown(t *testing.T) {
	cfg := config.Config{Audio: config.Audio{BlockFrames: 64}}
	for _, mode := range []string{"fixed", "library"} {
		t.Run(mode, func(t *testing.T) {
			d := newDiagnostics(cfg, false)
			l := newLibraryReport(cfg)
			if mode == "library" {
				d = l.stream(cfg)
			}
			now := 10 * time.Second
			d.now = func() time.Duration { return now }
			d.record(time.Second, time.Second+time.Millisecond, 48, true, fadeObservation{}, -1, -1)
			d.afterStop()
			now += 2 * time.Second // Slow recording or settings save after device shutdown.
			dir := t.TempDir()
			f, err := os.CreateTemp(dir, "report")
			if err != nil {
				t.Fatal(err)
			}
			if mode == "library" {
				l.finishStream(d, false)
				err = writeDiagnostics(f, time.Second, l)
			} else {
				err = d.finish(f, time.Second)
			}
			if err != nil {
				t.Fatal(err)
			}
			nodes := filepath.Join(dir, "nodes.json")
			if err := os.WriteFile(nodes, []byte(`[{"node":1,"at_ms":10000,"err":0},{"node":1,"at_ms":11000,"err":1}]`), 0600); err != nil {
				t.Fatal(err)
			}
			var b bytes.Buffer
			if err := reader.SummaryWithNodes(&b, f.Name(), nodes); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(strings.Join(strings.Fields(b.String()), " "), "1 10000.000 11000.000 1 — —") {
				t.Fatal("counted time after device shutdown")
			}
			if d.live != nil && d.live.Closed != 10*time.Second {
				t.Fatal(d.live.Closed)
			}
		})
	}
}
