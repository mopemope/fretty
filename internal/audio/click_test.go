package audio

import (
	"bytes"
	"encoding/binary"
	"math"
	"testing"
)

func TestClickRoute(t *testing.T) {
	r, err := newNAMRoute(2, 1, 256, []byte(doubleGainModel))
	if err != nil {
		t.Fatal(err)
	}
	r.analysis = &analysis{}
	r.mono.SetMuted(false)
	r.mono.SetMetronome(120)
	in := bytes.Repeat(pcm(.8, .125), 256)
	out := make([]byte, 256*8)
	r.data(out, in, 256)
	peaks := r.mono.TakePeaks()
	first := math.Float32frombits(binary.NativeEndian.Uint32(out))
	if first != .25+float32(.032) || peaks.Input != .125 || peaks.Output != first || r.analysis.write.Load() != 0 {
		t.Fatal(first, peaks)
	}
	for i := range 256 {
		if !bytes.Equal(out[i*8:i*8+4], out[i*8+4:i*8+8]) {
			t.Fatal(i)
		}
	}
	r.mono.ToggleTuner()
	r.mono.SetMetronome(120)
	r.data(out, in, 256)
	if r.analysis.slots[0].samples[0] != .125 || !bytes.Equal(out[255*8:], pcm(.125, .125)) {
		t.Fatal("tuner")
	}
	r.mono.ToggleTuner()
	r.mono.SetMetronome(120)
	copy(in[255*8:], pcm(0, math.MaxFloat32))
	for range 2 {
		r.data(out, in, 256)
		if r.fault.Load() != faultInference || !bytes.Equal(out, make([]byte, len(out))) {
			t.Fatal("fault")
		}
		clear(in)
	}
}
