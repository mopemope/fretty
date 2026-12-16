// Package audio connects one interleaved guitar channel to stereo output.
package audio

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync/atomic"

	"github.com/mopemope/fretty.go/internal/dsp"
)

type route struct {
	mono              *dsp.Mono
	channels, channel int
	scratch           []float32
	invalid           atomic.Bool
	stopped           atomic.Bool
}

func newRoute(channels, channel, frames int) (*route, error) {
	if frames < 1 || frames > 512 {
		return nil, fmt.Errorf("不正なブロック長 %d", frames)
	}
	if channels < 1 || channels > 32 || channel < 0 || channel >= channels {
		return nil, fmt.Errorf("入力 %d ch に input_channel=%d は指定できません", channels, channel)
	}
	return &route{mono: &dsp.Mono{}, channels: channels, channel: channel, scratch: make([]float32, frames)}, nil
}

// newNAMRoute prepares the model and scratch storage before callbacks start.
func newNAMRoute(channels, channel, frames int, data []byte) (*route, error) {
	r, err := newRoute(channels, channel, frames)
	if err != nil {
		return nil, err
	}
	r.mono, err = dsp.NewNAM(data)
	if err != nil {
		return nil, err
	}
	return r, nil
}

// data borrows malgo's native-endian F32 buffers for this call only.
// Fixed-size callbacks can be shorter but must never exceed the scratch space.
func (r *route) data(out, in []byte, frames uint32) {
	if uint64(frames) > uint64(len(r.scratch)) || len(out) != int(frames)*8 || len(in) != int(frames)*r.channels*4 {
		clear(out)
		r.invalid.Store(true)
		return
	}
	if r.invalid.Load() || r.stopped.Load() {
		clear(out)
		return
	}
	samples := r.scratch[:frames]
	for i := range samples {
		offset := (i*r.channels + r.channel) * 4
		samples[i] = math.Float32frombits(binary.NativeEndian.Uint32(in[offset:]))
	}
	if !r.mono.Process(samples, samples) {
		clear(out)
		r.invalid.Store(true)
		return
	}
	for i, x := range samples {
		bits := math.Float32bits(x)
		binary.NativeEndian.PutUint32(out[i*8:], bits)
		binary.NativeEndian.PutUint32(out[i*8+4:], bits)
	}
}
