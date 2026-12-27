//go:build cgo

package audio

import (
	"testing"
	"time"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

func TestDiagnosticsTransition(t *testing.T) {
	for _, tc := range []struct {
		name, abort, outcome string
		frames               int
		restart              bool
	}{
		{"complete", "", "gapless", 512, false},
		{"short", "short_block", "fallback", 127, true},
		{"zero", "short_block", "fallback", 0, true},
		{"over", "deadline", "fallback", 512, true},
		{"cancel", "muted", "incomplete", 512, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var cfg config.Config
			l := newLibraryReport(cfg)
			d := l.stream(cfg)
			var clock time.Duration
			d.now = func() time.Duration { clock += time.Millisecond; return clock }
			var cpu time.Duration
			d.cpu = func() time.Duration { cpu += time.Microsecond; return cpu }
			r, _ := newBypassRoute(1, 0, 512)
			old := r.active.Load()
			old.SetMuted(false)
			cb := r.callbacks(d).Data
			block := func(n int) { cb(make([]byte, 8*n), make([]byte, 4*n), uint32(n)) }
			block(512)
			ctx := l.request(d)(t.Context(), true)
			traceFrom(ctx).decision("admitted")
			poll := r.startFade(ctx, old, &dsp.Mono{})
			r.pending.Load().deadline = time.Second
			if tc.name == "over" {
				r.pending.Load().deadline = -1
			}
			if tc.name == "cancel" {
				old.SetMuted(true)
			}
			block(tc.frames)
			if tc.name == "complete" {
				block(512)
			}
			if done, ok := poll(); !done || ok != (tc.name == "complete") {
				t.Fatal("bad acknowledgement")
			}
			block(512)
			l.finishStream(d, tc.restart)
			x := d.live.Switches[0]
			states := d.live.States
			if states.Muted.Count+states.Unmuted.Count != 2 || states.SwitchMuted.Count+states.SwitchUnmuted.Count != x.Load.Count ||
				tc.name == "complete" && states.SwitchUnmuted.Count != 2 || tc.name != "complete" && states.SwitchUnmuted.Count != 0 {
				t.Fatalf("unexpected output gate for %s: %+v", tc.name, states)
			}
			if d.live.Regular.Thread.Samples != 2 || x.Load.Thread.Samples != x.Load.Count {
				t.Fatal("misattributed CPU samples")
			}
			if x.Outcome != tc.outcome || x.Abort != tc.abort || d.live.Regular.Count != 2 {
				t.Fatalf("%s %s steady=%d", x.Outcome, x.Abort, d.live.Regular.Count)
			}
			if tc.name == "complete" && (x.Load.Count != 2 || x.Load.Total != 2*time.Millisecond || x.Load.Max != time.Millisecond || x.Load.P99 != time.Millisecond || x.Applied != x.Load.End || x.FadeStart != x.Load.First) {
				t.Fatal("missing overlap or final callback")
			}
			if tc.name == "short" && x.Load.MinFrames != 127 {
				t.Fatal("short block")
			}
			if tc.name == "zero" && x.Load.Count != 0 {
				t.Fatal("counted empty block")
			}
		})
	}
}

func TestDiagnosticsSwitchLimits(t *testing.T) {
	var cfg config.Config
	l := newLibraryReport(cfg)
	d := l.stream(cfg)
	request := l.request(d)
	r, _ := newBypassRoute(1, 0, 128)
	r.active.Load().SetMuted(false)
	if fade, err := r.evaluate(request(t.Context(), true), config.Preset{}, &library.Ready{Mono: &dsp.Mono{}}); fade != nil || err != nil {
		t.Fatal("unassessed", err)
	}
	for range 127 {
		request(t.Context(), true)
	}
	if traceFrom(request(t.Context(), true)) != nil {
		t.Fatal("unbounded requests")
	}
	d.record(1, 2, 128, false, fadeObservation{pending: true}, 0, 1)
	l.finishStream(d, true)
	if d.live.States.SwitchUnmuted.Count != 1 || d.live.Switches[0].Decision != "unassessed" || d.live.Regular.Count != 0 || len(d.live.Switches) != 128 || d.live.Switches[127].Outcome != "incomplete" || l.SwitchesDropped != 1 {
		t.Fatal("misattributed a dropped request")
	}
	for range 64 {
		l.stream(cfg)
	}
	if len(l.Streams) != 64 || l.Dropped != 1 {
		t.Fatal("stream limit")
	}
}

func TestDiagnosticsTransitionAllocs(t *testing.T) {
	var cfg config.Config
	l := newLibraryReport(cfg)
	d := l.stream(cfg)
	r, _ := newBypassRoute(1, 0, 128)
	old := r.active.Load()
	old.SetMuted(false)
	r.startFade(l.request(d)(t.Context(), true), old, &dsp.Mono{})
	r.pending.Load().deadline = time.Second
	r.pending.Load().pos = -1000000
	cb := r.callbacks(d).Data
	out, in := make([]byte, 128*8), make([]byte, 128*4)
	if n := testing.AllocsPerRun(100, func() { cb(out, in, 128) }); n != 0 || d.live.last.record.Load.Count != 101 {
		t.Fatalf("allocs %v", n)
	}
}

func TestDiagnosticsRestartAtStreamLimit(t *testing.T) {
	var cfg config.Config
	l := newLibraryReport(cfg)
	for i := range cap(l.Streams) {
		d := l.stream(cfg)
		d.live.Closing = time.Duration(i+1) * time.Second
		l.finishStream(d, true)
	}
	last := l.Streams[len(l.Streams)-1]
	for _, elapsed := range []time.Duration{5 * time.Millisecond, 2 * time.Second} {
		d := l.stream(cfg)
		d.live.Started = last.Closing + elapsed
		l.finishStream(d, true)
		if last.RestartNS != 5*time.Millisecond {
			t.Fatalf("last retained restart = %v after %d dropped streams", last.RestartNS, l.Dropped)
		}
	}
}

func TestDiagnosticsFailedRestart(t *testing.T) {
	var cfg config.Config
	l := newLibraryReport(cfg)
	first := l.stream(cfg)
	first.live.Closing = time.Second
	l.finishStream(first, true)
	failed := l.stream(cfg)
	failed.fail("open", 2*time.Second)
	l.finishStream(failed, false)
	if first.live.RestartNS != 0 || l.awaitingRestart != nil || failed.live.Fault == nil || failed.live.Fault.Kind != "open" {
		t.Fatal("failed open recorded as a restart")
	}
}
