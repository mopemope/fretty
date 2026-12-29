//go:build cgo

package audio

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/toneplan"
	"github.com/mopemope/fretty/internal/tui"
)

func TestDIReamp(t *testing.T) {
	t.Setenv("XDG_DATA_HOME", t.TempDir())
	m := prepared(t, stereoRig(t, .5, -2))
	r, err := newRoute(2, 1, 512, m)
	if err != nil {
		t.Fatal(err)
	}
	r.recording = newRecorder(512)
	m.SetGains(-6, -8)
	m.SetMuted(false)
	m.SetMetronome(120)
	r.recording.StartDI()
	if !waitRecording(t, r.recording, true).DI {
		t.Fatal("missing DI status")
	}
	// The selected channel has exact binary fractions. Reject even a single
	// mixed click, gain adjustment or accidental PCM16 quantization.
	const n = 48013
	var want []float32
	for i := 0; i < n; i += 512 {
		var in []byte
		for j := 0; j < min(512, n-i); j++ {
			x := float32((i+j)%32-16)/64 + 0.000001
			want = append(want, x)
			in = append(in, pcm(.4, x)...)
		}
		r.data(in, in, uint32(len(in)/8))
	}
	r.recording.Stop()
	s := waitRecording(t, r.recording, false)
	if s.Err != nil || s.Frames != n || !strings.HasSuffix(s.Path, ".di.wav") {
		t.Fatal(s)
	}
	takes, err := recording.Recent(1)
	if err != nil || len(takes) != 1 || takes[0].Path != s.Path || takes[0].Frames != n {
		t.Fatal(takes, err)
	}
	if player, e := recording.OpenPlayer(s.Path); e == nil {
		player.Close()
		t.Fatal("DI accepted as stereo")
	} else if !strings.Contains(e.Error(), "--reamp") {
		t.Fatal(e)
	}
	dry, err := dsp.ReadDI(s.Path)
	if err != nil || len(dry) != n {
		t.Fatal(len(dry), err)
	}
	for i, x := range dry {
		if x != want[i] {
			t.Fatal(i, x, want[i])
		}
	}
	cfg := config.Config{ReampDI: s.Path, ReampBPM: 90, Blind: true, MatchLoudness: true}
	dir := t.TempDir()
	for i, g := range []float32{1, 2} {
		cab := stereoRig(t, g, -.5*g).Blocks[0].File
		path := filepath.Join(dir, fmt.Sprintf("cab%d.json", i))
		body := fmt.Sprintf(`{"schema_version":1,"name":"test","input_db":0,"output_db":0,"blocks":[{"id":"cab","kind":"ir","file":%q,"mix":1,"in_db":0,"out_db":0,"bypass":false}]}`, cab)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		cfg.Compare[i] = path
	}
	extended := cfg
	extended.ReampTailMS = 500
	if _, loop, err := prepareComparison(t.Context(), extended); err != nil || loop.LoopFrames != n+24000 {
		t.Fatal(loop, err)
	}
	extended.Compare = [2]string{}
	if padded, err := readReampDI(extended); err != nil || len(padded) != n+24000 || !slices.Equal(padded[:n], want) || !slices.Equal(padded[n:], make([]float32, 24000)) {
		t.Fatal(len(padded), err)
	}
	source, c, err := prepareComparison(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	if c.BPM != 90 || !c.Blind || !c.Loudness || c.LoopFrames != n || c.Names[0] == c.Names[1] {
		t.Fatal("controls")
	}
	for i, path := range c.Names {
		target := 0.
		if path == cfg.Compare[1] {
			target = -20 * math.Log10(2)
		} else if path != cfg.Compare[0] {
			t.Fatal(path)
		}
		if math.Abs(c.MatchDB[i]-target) > 1e-5 {
			t.Fatal(path, c.MatchDB)
		}
	}
	route, _ := newBypassRoute(1, 0, 512)
	cb := source(route)
	out := bytes.Repeat([]byte{255}, 512*8)
	cb(out, nil, 512)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("muted start")
	}
	route.active.Load().SetMuted(false)
	c.Generation.Add(1)
	for b := range 100 {
		if b == 10 {
			c.Second.Store(true)
		}
		cb(out, nil, 512)
		for j := range 512 {
			i := (b*512 + j) % n
			x := want[i] * (float32(min(i, n-1-i, 240)) / 240)
			for k, y := range []float32{x, -x / 2} {
				got := math.Float32frombits(binary.NativeEndian.Uint32(out[j*8+k*4:]))
				if math.Abs(float64(got-y)) > 1e-6 {
					t.Fatalf("frame %d ch %d got %g want %g", i, k, got, y)
				}
			}
		}
	}
	if c.Heard[0].Load() != 5120 || c.Heard[1].Load() < 19200 || c.VoteA != [4]int{} {
		t.Fatal("played counts or level-only preference", c.Heard[0].Load(), c.Heard[1].Load(), c.VoteA)
	}
	if a := testing.AllocsPerRun(100, func() { cb(out, nil, 512) }); a != 0 {
		t.Fatal(a)
	}
	// With matching off, the revealed path must identify the actual audio.
	cfg.MatchLoudness = false
	source, c, err = prepareComparison(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	cb = source(route)
	for i, path := range c.Names {
		c.Second.Store(i == 1)
		c.Generation.Add(1)
		cb(out, nil, 512)
		gain := float32(1)
		if path == cfg.Compare[1] {
			gain = 2
		}
		if got := math.Float32frombits(binary.NativeEndian.Uint32(out[256*8:])); got != want[256]*gain {
			t.Fatal(path, got)
		}
	}
	cfg.MatchLoudness = true
	// A short DI works without matching, but cannot yield integrated LUFS.
	short := testIRRig(t, 500, []float32{1}).Blocks[1].File
	raw, err := os.ReadFile(short)
	if err != nil {
		t.Fatal(err)
	}
	binary.LittleEndian.PutUint32(raw[44+250*4:], math.Float32bits(.25))
	if err := os.WriteFile(short, raw, 0600); err != nil {
		t.Fatal(err)
	}
	cfg.ReampDI = short
	if _, _, err := prepareComparison(t.Context(), cfg); err == nil || !strings.Contains(err.Error(), "LUFS") {
		t.Fatal(err)
	}
	cfg.Compare[1] = ""
	cfg.Blind, cfg.MatchLoudness = false, false
	if _, _, err := prepareComparison(t.Context(), cfg); err != nil {
		t.Fatal(err)
	}
}

func TestDILimit(t *testing.T) {
	r := newRecorder(512)
	var take take
	take.result.DI = true
	take.state.Store(producing | uint64(recording.MaxDIFrames-3))
	r.publish(&take, make([]byte, 512*4))
	if take.state.Load() != stopped|blockStep|uint64(recording.MaxDIFrames) || r.lengths[0] != 12 {
		t.Fatal(take.state.Load(), r.lengths[0])
	}
}

func TestReampCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, _, err := prepareComparison(ctx, config.Config{ReampDI: "missing"}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

func TestReampReusableBuffers(t *testing.T) {
	var s toneplan.Reamp
	s.Pair.DI.Frames = 24000
	s.BPM = 121
	for i := range s.Rigs {
		if i == 1 {
			if _, _, err := selectedReamp(s, true, false); err == nil {
				t.Fatal("blind with one Rig")
			}
			if _, _, err := selectedReamp(s, false, false); err != nil {
				t.Fatal(err)
			}
		}
		track := make([]float32, s.Pair.DI.Frames)
		for j := range track {
			track[j] = float32(2 - i)
		}
		loop := &toneplan.Loop{Name: fmt.Sprint(i), Audio: [2][]float32{track, track}}
		loop.Row.TruePeak = float64(2 - i)
		loop.Row.LUFS = new(float64(-12 - i*8))
		s.Rigs[i] = loop
	}
	for _, match := range []bool{false, true, false} {
		source, c, err := selectedReamp(s, true, match)
		if err != nil || !c.Blind || c.Loudness != match || c.BPM != 121 {
			t.Fatal(err)
		}
		r, _ := newBypassRoute(1, 0, 128)
		cb := source(r)
		out := bytes.Repeat([]byte{255}, 128*8)
		cb(out, nil, 128)
		if !bytes.Equal(out, make([]byte, len(out))) {
			t.Fatal("unmuted startup")
		}
		r.active.Load().SetMuted(false)
		if n := testing.AllocsPerRun(100, func() { cb(out, nil, 128) }); n != 0 {
			t.Fatal("allocs", n)
		}
		if s.Rigs[0].Audio[0][512] != 2 || s.Rigs[1].Audio[1][512] != 1 || s.Rigs[0].Row.Trim != nil {
			t.Fatal("mutated pinned A/B")
		}
	}
}

func TestTournamentStream(t *testing.T) {
	di := testIRRig(t, 24000, []float32{1}).Blocks[1].File
	data, err := os.ReadFile(di)
	if err != nil {
		t.Fatal(err)
	}
	for i := range 24000 {
		binary.LittleEndian.PutUint32(data[44+i*4:], math.Float32bits(float32(i%32-16)/64))
	}
	if err := os.WriteFile(di, data, 0600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{ReampDI: di, Blind: true, MatchLoudness: true}
	for i, gain := range []float32{.25, .5, 1} {
		cab := stereoRig(t, gain, -gain).Blocks[0].File
		path := filepath.Join(t.TempDir(), "cab.json")
		body := fmt.Sprintf(`{"schema_version":1,"name":"test","input_db":0,"output_db":0,"blocks":[{"id":"cab","kind":"ir","file":%q,"mix":1,"in_db":0,"out_db":0,"bypass":false}]}`, cab)
		if err := os.WriteFile(path, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		if i < 2 {
			cfg.Compare[i] = path
		} else {
			cfg.TournamentExtra[0] = path
		}
	}

	source, c, err := prepareComparison(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := newBypassRoute(1, 0, 512)
	cb := source(r)
	out := bytes.Repeat([]byte{1}, 512*8)
	cb(out, nil, 512)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("unmuted startup")
	}
	m := c.Match.Load()
	// Even when the quietest Rig has a bye, use its gain for every
	// match. The impulses and DI are exact binary fractions.
	for _, track := range m.Tracks {
		if track[0][256] != -.0625 || track[1][256] != .0625 {
			t.Fatal(track[0][256], track[1][256])
		}
	}
	c.Generation.Add(1)
	mono := r.active.Load()
	mono.SetMuted(false)
	if n := testing.AllocsPerRun(50, func() { cb(out, nil, 512) }); n != 0 {
		t.Fatal(n)
	}
	if m.Heard[0].Load() < 19200 || m.Heard[1].Load() != 0 {
		t.Fatal("wrong side credited")
	}
	// Race the callback with rapid muted round changes.
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			cb(out, nil, 512)
		}
	}()
	for range 100 {
		mono.SetMuted(true)
		c.Match.Store(&tui.Match{Tracks: m.Tracks})
		c.Generation.Add(1)
		mono.SetMuted(false)
	}
	<-done
	mono.SetMuted(true)
	c.Match.Store(nil)
	cb(out, nil, 512)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("audio after results")
	}
	alias := filepath.Join(t.TempDir(), "alias.json")
	if err := os.Link(cfg.Compare[0], alias); err != nil {
		t.Fatal(err)
	}
	cfg.TournamentExtra[0] = alias
	if _, _, err := prepareComparison(t.Context(), cfg); err == nil || !strings.Contains(err.Error(), "same Rig") {
		t.Fatal("duplicate entrant", err)
	}
	cfg.TournamentExtra[0] = "missing.json"
	if _, _, err := prepareComparison(t.Context(), cfg); err == nil {
		t.Fatal("partial bracket")
	}
}
