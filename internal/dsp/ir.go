package dsp

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
)

const maxTaps = 4096

var errWave = errors.New("Use a 48 kHz mono or stereo WAV IR (PCM16, PCM24 or float32)")

func (b Block) irLimit() int {
	if b.Role == "room" || b.Role == "reverb" {
		return maxRoomTaps
	}
	return maxTaps
}

// ValidateIR checks one draft stage without constructing the convolver.
// Placement and aggregate memory limits require a complete Rig.
func (b Block) ValidateIR(data []byte) error {
	_, err := decodeWave(data, b.irLimit())
	return err
}

func decodeIR(w []byte) ([][]float32, error) {
	return decodeWave(w, maxTaps)
}
func decodeWave(w []byte, limit int) ([][]float32, error) {
	le := binary.LittleEndian
	if len(w) < 12 || string(w[:4]) != "RIFF" || string(w[8:12]) != "WAVE" || uint64(le.Uint32(w[4:])) != uint64(len(w)-8) {
		return nil, errWave
	}
	var format, data []byte
	for rest := w[12:]; len(rest) > 0; {
		if len(rest) < 8 {
			return nil, errWave
		}
		n := uint64(le.Uint32(rest[4:]))
		end := 8 + n + n%2
		if end > uint64(len(rest)) {
			return nil, errWave
		}
		switch string(rest[:4]) {
		case "fmt ":
			if format != nil {
				return nil, errWave
			}
			format = rest[8 : 8+n]
		case "data":
			if data != nil || format == nil {
				return nil, errWave
			}
			data = rest[8 : 8+n]
		}
		rest = rest[end:]
	}
	if len(format) != 16 && !(len(format) == 18 && le.Uint16(format[16:]) == 0) {
		return nil, errWave
	}
	kind, bits := le.Uint16(format), le.Uint16(format[14:])
	if !(kind == 1 && (bits == 16 || bits == 24) || kind == 3 && bits == 32) {
		return nil, errWave
	}
	width := int(bits / 8)
	channels := int(le.Uint16(format[2:]))
	stride := channels * width
	if (channels != 1 && channels != 2) || le.Uint32(format[4:]) != 48000 || le.Uint32(format[8:]) != 48000*uint32(stride) || int(le.Uint16(format[12:])) != stride || len(data) == 0 || len(data)%stride != 0 {
		return nil, errWave
	}
	if len(data)/stride > limit {
		return nil, fmt.Errorf("IR exceeds %d samples per channel", limit)
	}
	frames := len(data) / stride
	planes := make([][]float32, channels)
	for c := range planes {
		planes[c] = make([]float32, frames)
	}
	for i := range frames {
		for _, taps := range planes {
			switch width {
			case 2:
				taps[i] = float32(int16(le.Uint16(data))) / 32768
			case 3:
				taps[i] = float32(int32(data[0])|int32(data[1])<<8|int32(int8(data[2]))<<16) / 8388608
			case 4:
				taps[i] = math.Float32frombits(le.Uint32(data))
				if !finite(taps[i]) {
					return nil, errWave
				}
			}
			data = data[width:]
		}
	}
	return planes, nil
}

type fir struct {
	tail          *fftTail
	length        int
	taps, history []float32
	pos           int
}

func newFIR(taps []float32) *fir {
	return &fir{length: len(taps), taps: taps, history: make([]float32, 2*len(taps))}
}

// Compute four adjacent outputs together, keeping the original tap order
// in each sum. The mirrored ring stores the newest input first.
func (f *fir) process(x []float32) {
	n := len(f.taps)
	if n < 4 {
		f.scalar(x)
		return
	}
	for len(x) >= 4 {
		if f.pos == 0 {
			f.pos = n
		}
		if f.pos < 4 {
			// Finish the ring before placing four inputs contiguously.
			m := f.pos
			f.scalar(x[:m])
			x = x[m:]
			continue
		}
		f.pos -= 4
		h := f.history[f.pos : f.pos+n+3]
		h[3], h[2], h[1], h[0] = x[0], x[1], x[2], x[3]
		var a, b, c, d float64
		for j, k := range f.taps {
			v := (*[4]float32)(h[j:])
			t := float64(k)
			a += t * float64(v[3])
			b += t * float64(v[2])
			c += t * float64(v[1])
			d += t * float64(v[0])
		}
		// The first three outputs still needed the old mirrored samples.
		copy(f.history[f.pos+n:f.pos+n+4], h[:4])
		if f.tail != nil {
			a += f.tail.step(x[0])
			b += f.tail.step(x[1])
			c += f.tail.step(x[2])
			d += f.tail.step(x[3])
		}
		x[0], x[1], x[2], x[3] = float32(a), float32(b), float32(c), float32(d)
		x = x[4:]
	}
	f.scalar(x)
}

func (f *fir) scalar(x []float32) {
	n := len(f.taps)
	for i, v := range x {
		if f.pos == 0 {
			f.pos = n
		}
		f.pos--
		f.history[f.pos], f.history[f.pos+n] = v, v
		h := f.history[f.pos : f.pos+n]
		var sum float64
		for j, k := range f.taps {
			sum += float64(k) * float64(h[j])
		}
		if f.tail != nil {
			sum += f.tail.step(v)
		}
		x[i] = float32(sum)
	}
}
