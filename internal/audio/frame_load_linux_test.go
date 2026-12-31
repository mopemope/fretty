//go:build cgo

package audio

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	reader "github.com/mopemope/fretty/internal/diagnostics"
)

func TestFrameLoadComparison(t *testing.T) {
	var paths []string
	for _, variable := range []string{"0", "1"} {
		t.Setenv("FRETTY_VARIABLE_CALLBACK", variable)
		d := newDiagnostics(config.Config{Audio: config.Audio{BlockFrames: 256}}, false)
		r, _ := newBypassRoute(1, 0, 256)
		r.configureVariable(&malgo.DeviceConfig{}, d)
		var now time.Duration
		add := func(n uint32, muted bool, elapsed time.Duration) {
			d.record(now, now+elapsed, n, muted, fadeObservation{}, -1, -1)
			now += elapsed + time.Microsecond
		}
		for range 99 {
			add(48, false, budget(48)/2)
		}
		add(48, false, budget(48)*2)
		add(48, true, budget(48))
		add(1, false, budget(1)+1)
		if d.Variable {
			add(2048, true, budget(2048)/4)
		}
		f, err := os.CreateTemp(t.TempDir(), "frames")
		if err != nil {
			t.Fatal(err)
		}
		if err = d.finish(f, time.Second); err != nil {
			t.Fatal(err)
		}
		paths = append(paths, f.Name())
		var out bytes.Buffer
		if err := reader.Summary(&out, f.Name()); err != nil {
			t.Fatal(err)
		}
		if !d.Variable {
			// A corrupt fixed report must not use its own requested size
			// as a bound for the reader's frame table.
			raw, err := os.ReadFile(f.Name())
			if err != nil {
				t.Fatal(err)
			}
			raw = bytes.ReplaceAll(raw, []byte(`"requested_frames":256`), []byte(`"requested_frames":2049`))
			raw = bytes.ReplaceAll(raw, []byte(`"max_frames":48`), []byte(`"max_frames":2049`))
			bad := f.Name() + ".invalid"
			if err = os.WriteFile(bad, raw, 0600); err != nil {
				t.Fatal(err)
			}
			var rejected bytes.Buffer
			if reader.Compare(&rejected, []string{f.Name(), bad}) == nil || rejected.Len() != 0 {
				t.Fatal("accepted invalid frame bounds or printed a partial comparison")
			}
		}
		got := strings.Join(strings.Fields(out.String()), " ")
		for _, want := range []string{"load_p99_% load_max_% Go_over over_%", "48 unmuted 100 50.000 200.000 1 1.000", "48 muted 1 100.000 100.000 0 0.000", "1 unmuted 1 100.005 100.005 1 100.000"} {
			if !strings.Contains(got, want) {
				t.Fatalf("missing %q", want)
			}
		}
	}
	var out bytes.Buffer
	if err := reader.Compare(&out, paths); err != nil {
		t.Fatal(err)
	}
	got := strings.Join(strings.Fields(out.String()), " ")
	if strings.Count(got, "48 unmuted 100 50.000 200.000 1 1.000") != 2 || strings.Count(got, "2048 muted 1 25.000 25.000 0 0.000") != 1 {
		t.Fatal(got)
	}
}

func TestFrameLoadCapacity(t *testing.T) {
	t.Setenv("FRETTY_VARIABLE_CALLBACK", "1")
	d := newDiagnostics(config.Config{Audio: config.Audio{BlockFrames: 64}}, false)
	r, _ := newBypassRoute(1, 0, 64)
	r.configureVariable(&malgo.DeviceConfig{}, d)
	var now time.Duration
	for n := uint32(1); n <= reader.MaxVariableFrames; n++ {
		for _, muted := range []bool{true, false} {
			end := now + budget(n) + 1
			d.record(now, end, n, muted, fadeObservation{}, -1, -1)
			now = end
		}
	}
	if len(d.summary().FrameLoads) != 2*reader.MaxVariableFrames {
		t.Fatal("missing sizes")
	}
	f, err := os.CreateTemp(t.TempDir(), "all")
	if err != nil {
		t.Fatal(err)
	}
	if err = d.finish(f, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	t.Log("report bytes", info.Size())
	var out bytes.Buffer
	if err = reader.Summary(&out, f.Name()); err != nil {
		t.Fatal(err)
	}
}

func TestFrameLoadAllocs(t *testing.T) {
	for _, variable := range []string{"0", "1"} {
		t.Setenv("FRETTY_VARIABLE_CALLBACK", variable)
		d := newDiagnostics(config.Config{Audio: config.Audio{BlockFrames: 64}}, false)
		r, _ := newBypassRoute(1, 0, 64)
		r.configureVariable(&malgo.DeviceConfig{}, d)
		data := r.callbacks(d).Data
		in, out := make([]byte, 4*len(r.scratch)), make([]byte, 8*len(r.scratch))
		if a := testing.AllocsPerRun(100, func() {
			data(out, in, uint32(len(r.scratch)))
		}); a != 0 || d.Count != 101 {
			t.Fatal(variable, a, d.Count)
		}
	}
}

func TestFrameLoadBins(t *testing.T) {
	const period = time.Millisecond
	for _, tc := range []struct{ elapsed, want time.Duration }{
		{0, 0}, {1, 10 * time.Microsecond}, {period, period}, {period + 1, 1050 * time.Microsecond},
		{2 * period, 2 * period}, {2*period + 1, time.Hour},
	} {
		var h frameHistogram
		for range 99 {
			h.add(tc.elapsed, period)
		}
		h.add(time.Hour, period)
		if got := h.p99(period); got != tc.want {
			t.Fatal(tc, got)
		}
	}
}
