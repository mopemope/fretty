package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"os"
	"testing"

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
}
