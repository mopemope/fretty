//go:build cgo

package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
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
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/tui"
)

func comparisonModels(t *testing.T, gains [2]int) [2]string {
	dir := t.TempDir()
	var paths [2]string
	for i, gain := range gains {
		paths[i] = filepath.Join(dir, fmt.Sprintf("%d.nam", i))
		data := fmt.Sprintf(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":false},"weights":[%d]}`, gain)
		if err := os.WriteFile(paths[i], []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	return paths
}

func TestComparisonAligned(t *testing.T) {
	paths := comparisonModels(t, [2]int{1, 2})
	source, c, err := prepareComparison(t.Context(), config.Config{Compare: paths})
	if err != nil || c.TrimDB != 0 {
		t.Fatal(err)
	}
	r, _ := newBypassRoute(1, 0, 512)
	cb := source(r)
	out := bytes.Repeat([]byte{255}, 512*8)
	cb(out, nil, 512)
	if !bytes.Equal(out, make([]byte, len(out))) || c.Frame.Load() != 0 {
		t.Fatal("muted start")
	}
	dry := dryRiff()
	if len(dry) != 192000 {
		t.Fatal(len(dry))
	}
	pos := 0
	check := func(n int, gain func(int) float64) {
		t.Helper()
		cb(out[:n*8], nil, uint32(n))
		for i := range n {
			edge := float32(min(pos, len(dry)-1-pos, 240)) / 240
			want := float64(dry[pos]*edge) * gain(i)
			l, h := binary.NativeEndian.Uint32(out[8*i:]), binary.NativeEndian.Uint32(out[8*i+4:])
			if l != h || !(math.Abs(float64(math.Float32frombits(l))-want) < 1e-7) {
				t.Fatalf("pos=%d got %g want %g", pos, math.Float32frombits(l), want)
			}
			pos = (pos + 1) % len(dry)
		}
		if int(c.Frame.Load()) != pos {
			t.Fatal("cursor")
		}
	}
	c.Generation.Add(1)
	r.active.Load().SetMuted(false)
	check(511, func(int) float64 { return 1 })
	c.Second.Store(true)
	elapsed := 0
	for _, n := range []int{1, 64, 512, 411} {
		check(n, func(i int) float64 { return 1 + float64(min(960, elapsed+i+1))/960 })
		elapsed += n
	}
	for range 375 {
		check(512, func(int) float64 { return 2 })
	}
	r.active.Load().SetMuted(true)
	cb(out, nil, 512)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("mute")
	}
	pos = 0
	c.Generation.Add(1)
	r.active.Load().SetMuted(false)
	check(512, func(int) float64 { return 2 })
	if allocs := testing.AllocsPerRun(100, func() { c.Second.Store(!c.Second.Load()); cb(out, nil, 512) }); allocs != 0 || r.halted() {
		t.Fatal(allocs)
	}
	cb(out, nil, 513)
	if r.fault.Load() != faultBuffer || !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("oversize")
	}
}

func TestComparisonTrim(t *testing.T) {
	source, c, err := prepareComparison(t.Context(), config.Config{Compare: comparisonModels(t, [2]int{16, 32})})
	if err != nil || c.TrimDB >= 0 {
		t.Fatal(err)
	}
	r, _ := newBypassRoute(1, 0, 512)
	cb := source(r)
	r.active.Load().SetMuted(false)
	out := make([]byte, 512*8)
	for i, want := range []float32{.5, 1} {
		c.Second.Store(i == 1)
		c.Generation.Add(1)
		for range 375 {
			cb(out, nil, 512)
		}
		if peak := r.active.Load().TakePeaks().Output; peak != want {
			t.Fatal(peak, want)
		}
	}
}

func TestComparisonRejectBeforeOpen(t *testing.T) {
	cfg := config.Config{Riff: true, Compare: comparisonModels(t, [2]int{1, 2})}
	start := func(config.Audio, *dsp.Mono, io.Writer, *diagnostics, riffSource, *analysis, *recorder) (*stream, error) {
		t.Fatal("opened device")
		return nil, nil
	}
	if err := os.Remove(cfg.Compare[1]); err != nil {
		t.Fatal(err)
	}
	if err := runWith(t.Context(), cfg, nil, io.Discard, true, "", nil, start); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	// A finite but extreme convolution overflows on the sustained riff.
	body := `{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":64,"bias":false},"weights":[` + strings.Repeat("3e38,", 63) + "3e38]}"
	if err := os.WriteFile(cfg.Compare[1], []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	if err := runWith(t.Context(), cfg, nil, io.Discard, true, "", nil, start); !errors.Is(err, errInference) {
		t.Fatal(err)
	}
	cfg.Riff = false
	if err := runWith(t.Context(), cfg, nil, io.Discard, true, "", nil, start); err == nil {
		t.Fatal("capture allowed")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := prepareComparison(ctx, cfg); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestComparisonReverse(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 512)
	c := &tui.Comparison{}
	cb := comparisonCallback(r, c, [2][]float32{{1}, {-1}})
	r.active.Load().SetMuted(false)
	c.Second.Store(true)
	out := make([]byte, 480*8)
	cb(out, nil, 480)
	if !bytes.Equal(out[len(out)-8:], pcm(0, 0)) {
		t.Fatal("inverse midpoint")
	}
	c.Second.Store(false)
	cb(out, nil, 480)
	if !bytes.Equal(out[len(out)-8:], pcm(1, 1)) {
		t.Fatal("reverse")
	}
	r.stopped.Store(true)
	cb(out, nil, 480)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("stop")
	}
}

// Use two known constant outputs so device timing and rests in the riff
// cannot be mistaken for a successful switch.
func TestNullComparison(t *testing.T) {
	t.Run("riff", func(t *testing.T) { checkNullComparison(t, false) })
	t.Run("reamp", func(t *testing.T) { checkNullComparison(t, true) })
}

func checkNullComparison(t *testing.T, reamp bool) {
	cfg := config.Config{Riff: true, Audio: config.Audio{SampleRateHz: 48000, BlockFrames: 128}}
	dir := t.TempDir()
	for i := range cfg.Compare {
		path := filepath.Join(dir, fmt.Sprintf("constant%d.nam", i))
		cfg.Compare[i] = path
		body := fmt.Sprintf(`{"version":"0.5.4","architecture":"Linear","sample_rate":48000,"config":{"receptive_field":1,"bias":true},"weights":[0,%d]}`, 1-2*i)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	title := "RIFF COMPARE"
	if reamp {
		title = "REAMP LOOP"
		cfg.ReampDI = testIRRig(t, 4096, []float32{1}).Blocks[1].File
		for i, path := range cfg.Compare {
			cfg.Compare[i] = path + ".json"
			body := fmt.Sprintf(`{"schema_version":1,"name":"test","input_db":0,"output_db":0,"blocks":[{"id":"amp","kind":"nam","file":%q,"mix":1,"in_db":0,"out_db":0,"bypass":false}]}`, path)
			if err := os.WriteFile(cfg.Compare[i], []byte(body), 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
	var level atomic.Int32
	var playback *route
	start := func(a config.Audio, m *dsp.Mono, _ io.Writer, d *diagnostics, source riffSource, an *analysis, rec *recorder) (*stream, error) {
		if source == nil || an != nil || rec != nil || d != nil || !m.Muted() {
			return nil, errors.New("expected muted playback only")
		}
		r, err := newRoute(1, 0, a.BlockFrames, m)
		if err != nil {
			return nil, err
		}
		playback = r
		devctx, err := malgo.InitContext([]malgo.Backend{malgo.BackendNull}, malgo.ContextConfig{}, nil)
		if err != nil {
			return nil, err
		}
		s := &stream{ctx: devctx, route: r}
		cb := r.callbacks(nil)
		play := source(r)
		cb.Data = func(out, in []byte, n uint32) {
			play(out, in, n)
			if n > 0 {
				sample := math.Float32frombits(binary.NativeEndian.Uint32(out))
				switch {
				case sample > .12 && sample < .13:
					level.Store(1)
				case sample < -.12 && sample > -.13:
					level.Store(-1)
				case sample == 0:
					level.Store(0)
				}
			}
		}
		s.dev, err = malgo.InitDevice(devctx.Context, riffDevice(a, new(malgo.DeviceID)), cb)
		if err == nil {
			err = s.dev.Start()
		}
		if err != nil {
			s.close()
			return nil, err
		}
		s.started = true
		return s, nil
	}
	in, keys, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	defer keys.Close()
	screen := &screenProbe{name: title, ready: make(chan struct{})}
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	done := make(chan error, 1)
	go func() { defer close(done); done <- runWith(ctx, cfg, in, screen, true, "", nil, start) }()
	defer func() { cancel(); <-done }()
	select {
	case <-screen.ready:
	case err := <-done:
		t.Fatalf("early exit: %v", err)
	case <-ctx.Done():
		t.Fatal("no comparison screen")
	}
	if level.Load() != 0 {
		t.Fatal("unmuted startup")
	}
	for _, step := range []struct {
		key  string
		want int32
	}{{"u", 1}, {"c", -1}, {"m", 0}, {"cu", 1}, {"q", 0}} {
		if _, err := keys.WriteString(step.key); err != nil {
			t.Fatal(err)
		}
		for step.key != "q" && level.Load() != step.want {
			if ctx.Err() != nil {
				t.Fatalf("%s: level %d", step.key, level.Load())
			}
			time.Sleep(time.Millisecond)
		}
	}
	if err := <-done; err != nil || ctx.Err() != nil || !playback.stopped.Load() || !playback.active.Load().Muted() {
		t.Fatalf("shutdown: %v %v", err, ctx.Err())
	}
}

func TestComparisonRapidRestart(t *testing.T) {
	r, _ := newBypassRoute(1, 0, 64)
	c := &tui.Comparison{}
	cb := comparisonCallback(r, c, [2][]float32{{.25, .5, .75}, {-.25, -.5, -.75}})
	mono := r.active.Load()
	out := make([]byte, 8)
	for i := range 100 {
		// No callback between mute and unmute. Always start at sample zero.
		mono.SetMuted(true)
		c.Second.Store(i%2 == 1)
		c.Generation.Add(1)
		mono.SetMuted(false)
		cb(nil, nil, 0)
		cb(out, nil, 1)
		want := float32(.25)
		if i%2 == 1 {
			want = -want
		}
		if c.Frame.Load() != 1 || !bytes.Equal(out, pcm(want, want)) {
			t.Fatalf("restart %d: %x", i, out)
		}
	}
}

func TestComparisonMatchRMS(t *testing.T) {
	for _, gains := range [][2]int{{1, 2}, {32, 16}} {
		source, c, err := prepareComparison(t.Context(), config.Config{Compare: comparisonModels(t, gains), ExtendedRiff: true, MatchRMS: true})
		if err != nil {
			t.Fatal(err)
		}
		if !c.Extended || !c.Matched || c.MatchDB[0] > 0 || c.MatchDB[1] > 0 || math.Abs(c.MatchDB[1]-c.MatchDB[0]-20*math.Log10(float64(gains[0])/float64(gains[1]))) > 1e-6 {
			t.Fatal(c.MatchDB)
		}
		r, _ := newBypassRoute(1, 0, 512)
		cb := source(r)
		r.active.Load().SetMuted(false)
		loop := make([]byte, 192000*8)
		for i := range gains {
			c.Second.Store(i == 1)
			c.Generation.Add(1)
			for j := 0; j < len(loop); j += 512 * 8 {
				var out [512 * 8]byte
				cb(out[:], nil, 512)
				if i == 0 {
					copy(loop[j:], out[:])
				} else if !bytes.Equal(loop[j:j+len(out)], out[:]) {
					t.Fatal("unequal loops", j)
				}
			}
			peak := r.active.Load().TakePeaks().Output
			if peak <= 0 || peak > 1 || r.halted() || c.Frame.Load() != 0 {
				t.Fatal(peak)
			}
		}
	}
	if _, _, err := prepareComparison(t.Context(), config.Config{Compare: comparisonModels(t, [2]int{1, 0}), MatchRMS: true}); err == nil {
		t.Fatal("matched silence")
	}
}

// Render each factor independently in 128-frame blocks with explicit
// trailing silence. Check alignment and RMS trim through the stereo callback.
func TestComparisonFactors(t *testing.T) {
	path := comparisonModels(t, [2]int{1, 2})[0]
	dry := dryRiff()
	for _, factors := range [][2]int{{1, 2}, {2, 4}} {
		cfg := config.Config{Compare: [2]string{path, path}, CompareFactors: factors}
		source, c, err := prepareComparison(t.Context(), cfg)
		if err != nil {
			t.Fatal(err)
		}
		r, _ := newBypassRoute(1, 0, 512)
		cb := source(r)
		r.active.Load().SetMuted(false)
		for i, f := range factors {
			if !c.Matched || c.MatchDB[i] > 0 || c.Factors[i] != f || c.Names[i] != filepath.Base(path) {
				t.Fatal(c.Names, c.MatchDB)
			}
			rig := dsp.Rig{Blocks: []dsp.Block{{ID: "amp", Kind: "nam", File: path, Mix: 1}}}
			m, err := new(dsp.RigBuilder).PrepareFactor(rig, f)
			if err != nil {
				t.Fatal(err)
			}
			m.SetMuted(false)
			delay := 0
			if f > 1 {
				delay = 48
			}
			want := make([]float32, len(dry)+delay)
			copy(want, dry)
			for j := 0; j < len(want); j += 128 {
				block := want[j:min(j+128, len(want))]
				if !m.Process(block, block) {
					t.Fatal("reference failed")
				}
			}
			want = want[delay:]
			c.Second.Store(i == 1)
			c.Generation.Add(1)
			gain := math.Pow(10, c.MatchDB[i]/20)
			for j := 0; j < len(want); j += 511 {
				var out [511 * 8]byte
				n := min(511, len(want)-j)
				cb(out[:n*8], nil, uint32(n))
				for k := range n {
					frame := j + k
					edge := float32(min(frame, len(want)-1-frame, 240)) / 240
					expected := float64(want[frame]*edge) * gain
					got := math.Float32frombits(binary.NativeEndian.Uint32(out[k*8:]))
					// Allow one float32 rounding at unity after converting trim back from dB.
					if !(math.Abs(float64(got)-expected) <= 1.2e-7) {
						t.Fatalf("%dx frame %d got %g want %g", f, frame, got, expected)
					}
				}
			}
			if c.Frame.Load() != 0 || r.halted() {
				t.Fatal("loop did not wrap cleanly")
			}
		}
	}
}
