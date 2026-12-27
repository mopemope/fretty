package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"testing"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/practice"
)

func TestPracticeRoute(t *testing.T) {
	path := testIRRig(t, 24000, []float32{0, 0}).Blocks[1].File
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for i := 44; i < len(data); i += 8 {
		binary.LittleEndian.PutUint32(data[i:], math.Float32bits(.25))
		binary.LittleEndian.PutUint32(data[i+4:], math.Float32bits(-.125))
	}
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	track, err := practice.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	r, err := newBypassRoute(1, 0, 128)
	if err != nil {
		t.Fatal(err)
	}
	mono := r.active.Load()
	in, out := bytes.Repeat(pcm(.125), 128), make([]byte, 128*8)
	s := practice.Default(track.Len(), 120)
	s.Volume, s.Loop, s.Speed = 0, true, 75
	plan, err := track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	r.data(out, in, 128)
	if !bytes.Equal(out, make([]byte, len(out))) || r.backing.Status().Frame != 0 {
		t.Fatal("muted transport")
	}
	mono.SetMuted(false)
	r.data(out, in, 128)
	if !bytes.Equal(out[96*8:], bytes.Repeat(pcm(.375, 0), 32)) {
		t.Fatal("stereo sum")
	}
	if v := mono.TakePeaks(); v.Input != .125 || v.Output != .375 {
		t.Fatal(v)
	}
	if n := testing.AllocsPerRun(1000, func() { r.data(out, in, 128) }); n != 0 {
		t.Fatal("allocations", n)
	}
	before := r.backing.Status()
	mono.ToggleTuner()
	r.data(out, in, 128)
	if r.backing.Status() != before {
		t.Fatal("backing in tuner")
	}
	mono.SetMuted(true)
	r.data(out, in, 128)
	if !bytes.Equal(out, make([]byte, len(out))) {
		t.Fatal("mute")
	}
	mono.ToggleTuner()
	r.backing.Stop()
	mono.SetMuted(false)
	r.data(out, in, 128)
	if !bytes.Equal(out, bytes.Repeat(pcm(.125, .125), 128)) {
		t.Fatal("release leaked into unmute")
	}

	// A fast mute/unmute can stop the backing between callbacks.
	plan, err = track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	r.data(out, in, 128)
	if !bytes.Equal(out[96*8:], bytes.Repeat(pcm(.375, 0), 32)) {
		t.Fatal("backing did not restart")
	}
	r.backing.Stop()
	mono.SetMuted(true)
	mono.SetMuted(false)
	r.data(out, in, 128)
	if !bytes.Equal(out, bytes.Repeat(pcm(.125, .125), 128)) {
		t.Fatal("backing survived a mute between callbacks")
	}
}

func TestPracticeRouteDelay(t *testing.T) {
	track, err := practice.Open(t.Context(), testIRRig(t, 48000, []float32{0}).Blocks[1].File)
	if err != nil {
		t.Fatal(err)
	}
	rig := testIRRig(t, 1, []float32{1})
	rig.Blocks = rig.Blocks[1:]
	rig.FX.Delay = dsp.Delay{Enabled: true, TimeMS: 10, Sync: "1/4", Mix: 1}
	m := prepared(t, rig)
	m.SetDelayTempo(120)
	r, err := newRoute(1, 0, 128, m)
	if err != nil {
		t.Fatal(err)
	}
	s := practice.Default(track.Len(), 120)
	m.SetMuted(false)
	s.Volume, s.Speed, s.Loop, s.FollowDelay = 0, 75, true, true
	plan, err := track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	in, out := make([]byte, 128*4), make([]byte, 128*8)
	copy(in, pcm(.25))
	for i := 0; i <= 32000; i += 128 {
		r.data(out, in, 128)
		clear(in)
		if i == 32000 {
			if !bytes.Equal(out[:8], pcm(.25, .25)) {
				t.Fatal("missing practice echo", out[:8])
			}
		} else if !bytes.Equal(out, make([]byte, len(out))) {
			t.Fatal("early echo", i)
		}
	}
	if n := testing.AllocsPerRun(1000, func() { r.data(out, in, 128) }); n != 0 {
		t.Fatal("allocs", n)
	}
	sessionEcho := func() {
		t.Helper()
		copy(in, pcm(.125))
		for i := 0; i < 24000; i += 128 {
			r.data(out, in, 128)
			clear(in)
			if i+128 > 24000 && !bytes.Equal(out[(24000-i)*8:][:8], pcm(.125, .125)) {
				t.Fatal("missing session echo")
			}
		}
	}
	r.backing.Stop()
	r.data(out, in, 128)
	r.data(out, in, 128)
	sessionEcho()

	plan, err = track.Prepare(t.Context(), s, 0)
	if err != nil {
		t.Fatal(err)
	}
	r.backing.Start(plan)
	r.data(out, in, 128)
	// Stop and mute after the backing tempo was captured, before the
	// guitar reads its plan. Discard the interrupted block and its tempo.
	play := m.BeginPlayback()
	tempo := r.backing.Block().Tempo()
	if tempo.BPM100 != 9000 {
		t.Fatal("missing practice tempo", tempo)
	}
	r.backing.Stop()
	m.SetMuted(true)
	m.SetMuted(false)
	var left, right [128]float32
	left[0] = .25
	if ok, muted, _ := play.ProcessPracticeGuitar(left[:], right[:], m.Generation(), tempo); !ok || !muted || left != [128]float32{} || right != [128]float32{} {
		t.Fatal("stopped practice tempo survived mute")
	}
	sessionEcho()
}
