//go:build cgo

package audio

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"testing"
	"time"

	"github.com/gen2brain/malgo"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/tui"
)

func TestDIEditCallback(t *testing.T) {
	di := &tui.DILoop{Dry: make([]float32, 480)}
	for i := range di.Dry {
		di.Dry[i] = .5
	}
	r, _ := newBypassRoute(1, 0, 512)
	m := r.active.Load()
	data := editSource(di)(r)
	out := make([]byte, 512*8)
	sample := func(i int) float32 { return math.Float32frombits(binary.NativeEndian.Uint32(out[i*4:])) }
	data(out, nil, 512)
	if !bytes.Equal(out, make([]byte, len(out))) || di.Frame.Load() != 0 {
		t.Fatal("startup")
	}
	m.SetGains(0, 0)
	m.SetMuted(false)
	data(out, nil, 512)
	if di.Frame.Load() != 32 || sample(0) != 0 || sample(958) != 0 || sample(960) != 0 || sample(480) < .062 || sample(480) > .064 || sample(480) != sample(481) {
		t.Fatal(di.Frame.Load(), sample(480), sample(481))
	}
	m.SetGains(0, -12)
	for range 10 {
		data(out[:480*8], nil, 480)
	}
	if sample(416) > .017 || sample(416) < .014 || di.Frame.Load() != 32 {
		t.Fatal("gain did not update", sample(416))
	}
	if a := testing.AllocsPerRun(100, func() { data(out, nil, 512) }); a != 0 {
		t.Fatal(a)
	}
	m.SetMuted(true)
	di.Generation.Add(1)
	data(out, nil, 512)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("muted playback")
	}
	preview := new(tui.DIComparison)
	for i := range preview.Tracks {
		for j := range preview.Tracks[i] {
			track := make([]float32, len(di.Dry))
			for k := range track {
				track[k] = float32(1-2*i) * float32(1-2*j) * .5
			}
			preview.Tracks[i][j] = track
		}
	}
	di.Preview.Store(preview)
	m.SetMuted(false)
	data(out[:8], nil, 1)
	if sample(0) < .062 || sample(1) != -sample(0) || di.Frame.Load() != 1 {
		t.Fatal("wrong stereo A or applied Rig twice")
	}
	preview.Second.Store(true)
	data(out[:480*8], nil, 480)
	if sample(0) < .062 || sample(958) != 0 || di.Frame.Load() != 1 {
		t.Fatal("wrong midpoint")
	}
	data(out[:480*8], nil, 480)
	if sample(958) > -.062 || sample(959) != -sample(958) {
		t.Fatal("wrong B")
	}
	if a := testing.AllocsPerRun(100, func() { data(out, nil, 512) }); a != 0 {
		t.Fatal(a)
	}
	m.SetMuted(true)
	di.Generation.Add(1)
	di.Preview.Store(nil)
	m.SetMuted(false)
	data(out[:8], nil, 1)
	if sample(0) != 0 || di.Frame.Load() != 1 {
		t.Fatal("mute did not restart")
	}
	data(out, nil, 513)
	if !bytes.Equal(out, make([]byte, len(out))) || r.fault.Load() != faultBuffer {
		t.Fatal("invalid block not silenced")
	}
}

func TestDIEditPlaybackOnly(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	w, err := recording.NewDI()
	if err != nil {
		t.Fatal(err)
	}
	if err = w.WriteBlock(bytes.Repeat(pcm(.25), 2000)); err != nil {
		t.Fatal(err)
	}
	path, err := w.Finish(nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	rig := stereoRig(t, .5, -.25)
	cfg := config.Config{Riff: true, ReampDI: path, ReampBPM: 90, Preset: config.Preset{Rig: &rig}}
	stop := errors.New("test open")
	calls := 0
	start := func(_ config.Audio, m *dsp.Mono, _ io.Writer, d *diagnostics, source riffSource, a *analysis, rec *recorder) (*stream, error) {
		calls++
		if source == nil || a != nil || rec != nil || d != nil || !m.Muted() {
			t.Fatal("expected only muted playback")
		}
		r, err := newRoute(1, 0, 512, m)
		if err != nil {
			t.Fatal(err)
		}
		data := source(r)
		out := make([]byte, 512*8)
		m.SetMuted(false)
		data(out, nil, 512)
		if bytes.Equal(out, make([]byte, len(out))) || r.halted() {
			t.Fatal("empty DI stream")
		}
		return nil, stop
	}
	run := func() error { return runWith(t.Context(), cfg, nil, io.Discard, true, "", nil, start) }
	if err := run(); !errors.Is(err, stop) || calls != 1 {
		t.Fatal(err, calls)
	}
	cfg.Riff = false
	if run() == nil || calls != 1 {
		t.Fatal("allowed capture")
	}
	cfg.Riff = true
	cfg.ReampDI += ".missing"
	if run() == nil || calls != 1 {
		t.Fatal("opened with invalid DI")
	}
}

func TestNullDIEdit(t *testing.T) {
	m := prepared(t, stereoRig(t, .5, -.25))
	r, err := newRoute(1, 0, 128, m)
	if err != nil {
		t.Fatal(err)
	}
	ctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := &stream{ctx: ctx, route: r}
	defer func() {
		if err := r.finalError(nil, s.close()); err != nil {
			t.Error(err)
		}
	}()
	di := &tui.DILoop{Dry: make([]float32, 1003)}
	for i := range di.Dry {
		di.Dry[i] = .25
	}
	cb := r.callbacks(nil)
	cb.Data = editSource(di)(r)
	s.dev, err = malgo.InitDevice(ctx.Context, riffDevice(config.Audio{SampleRateHz: 48000, BlockFrames: 128}, new(malgo.DeviceID)), cb)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.dev.Start(); err != nil {
		t.Fatal(err)
	}
	s.started = true
	wait := func(want float32) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
			if math.Abs(float64(m.TakePeaks().Output-want)) < .001 {
				return
			}
		}
		t.Fatalf("missing POST %g", want)
	}
	wait(0)
	m.SetMuted(false)
	wait(.125)
	m.SetMuted(true)
	di.Generation.Add(1)
	preview := new(tui.DIComparison)
	for i := range preview.Tracks {
		track := make([]float32, len(di.Dry))
		for j := range track {
			track[j] = .5 / float32(1+i)
		}
		preview.Tracks[i] = [2][]float32{track, track}
	}
	di.Preview.Store(preview)
	m.SetMuted(false)
	wait(.5)
	preview.Second.Store(true)
	wait(.25)
	m.SetMuted(true)
	di.Generation.Add(1)
	di.Preview.Store(nil)
	wait(0)
	m.SetMuted(false)
	wait(.125)
}

func TestDIEditMuteAdvancesNAM(t *testing.T) {
	// A one-sample delay must have consumed silence when the DI rewinds.
	const delay = `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":2,"bias":false},"weights":[0,1]}`
	r, err := newNAMRoute(1, 0, 256, []byte(delay))
	if err != nil {
		t.Fatal(err)
	}
	di := &tui.DILoop{Dry: make([]float32, 512)}
	di.Dry[254], di.Dry[255] = .25, .5
	data := editSource(di)(r)
	m := r.active.Load()
	m.SetMuted(false)
	out := make([]byte, 256*8)
	data(out, nil, 256)
	if bytes.Equal(out[255*8:], pcm(0, 0)) {
		t.Fatal("expected a delayed sample before mute")
	}
	m.SetMuted(true)
	di.Generation.Add(1)
	di.Frame.Store(0)
	data(out, nil, 256)
	if !bytes.Equal(out, make([]byte, len(out))) || di.Frame.Load() != 0 {
		t.Fatal("mute must stop the cursor and silence the entire block")
	}
	m.SetMuted(false)
	data(out[:8], nil, 1)
	if !bytes.Equal(out[:8], pcm(0, 0)) || di.Frame.Load() != 1 {
		t.Fatalf("previous pass leaked into the rewind: %g", math.Float32frombits(binary.NativeEndian.Uint32(out)))
	}

	// Interleave a mute and unmute between staging a dry sample and
	// processing it. Discarding only the output would leave the delay full.
	generation := di.Generation.Load()
	r.scratch[0] = .5
	m.SetMuted(true)
	di.Generation.Add(1)
	m.SetMuted(false)
	if r.processDI(m, di, generation, 1) {
		t.Fatal("accepted a stale block")
	}
	data(out[:8], nil, 1)
	if !bytes.Equal(out[:8], pcm(0, 0)) || r.halted() {
		t.Fatal("stale sample entered the delay")
	}
}

func TestDIEditInferenceFault(t *testing.T) {
	r, err := newNAMRoute(1, 0, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	di := &tui.DILoop{Dry: make([]float32, 512)}
	di.Dry[250] = math.MaxFloat32
	data := editSource(di)(r)
	r.active.Load().SetMuted(false)
	for range 2 {
		out := bytes.Repeat([]byte{255}, 256*8)
		data(out, nil, 256)
		if !bytes.Equal(out, make([]byte, len(out))) || r.fault.Load() != faultInference || di.Frame.Load() != 0 {
			t.Fatal("inference fault must latch silence and stop the loop")
		}
	}
}
