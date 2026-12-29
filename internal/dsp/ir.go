package dsp

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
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
	return decodeSamples(w, limit, false)
}

func decodeSamples(w []byte, limit int, di bool) ([][]float32, error) {
	return readWave(bytes.NewReader(w), len(w), limit, di, nil)
}

// DecodeBacking accepts CD-rate tracks as well as native-rate WAVs.
// Keep the exact sample rate and channel constraints of IRs and DI.
func DecodeBacking(w []byte, seconds int) ([][]float32, int, error) {
	return DecodeBackingReader(bytes.NewReader(w), len(w), seconds)
}

// DecodeBackingReader decodes a bounded, known-size WAV in blocks. Consume
// metadata and padding too so a caller can hash the original byte stream.
func DecodeBackingReader(r io.Reader, size, seconds int) ([][]float32, int, error) {
	var rate int
	planes, err := readWave(r, size, seconds, false, &rate)
	if err != nil {
		return nil, 0, fmt.Errorf("Use 44.1/48 kHz WAV up to %ds", seconds)
	}
	return planes, rate, nil
}

func readWave(r io.Reader, size, limit int, di bool, backingRate *int) ([][]float32, error) {
	var planes [][]float32
	err := walkWave(r, size, func(format []byte, n int) error {
		var err error
		planes, err = readWaveData(r, format, n, limit, di, backingRate)
		return err
	})
	if err != nil {
		return nil, err
	}
	return planes, nil
}

// WaveSampleRate inspects the container only. A matching rate does not
// replace format, sample and length validation on load.
func WaveSampleRate(data []byte) uint32 {
	r := bytes.NewReader(data)
	var rate uint32
	err := walkWave(r, len(data), func(format []byte, n int) error {
		if len(format) < 16 {
			return errWave
		}
		rate = binary.LittleEndian.Uint32(format[4:])
		_, err := r.Seek(int64(n), io.SeekCurrent)
		return err
	})
	if err != nil {
		return 0
	}
	return rate
}

// visit consumes exactly the data chunk, excluding its padding.
func walkWave(r io.Reader, size int, visit func([]byte, int) error) error {
	le := binary.LittleEndian
	var h [12]byte
	if _, err := io.ReadFull(r, h[:]); err != nil || size < 12 || string(h[:4]) != "RIFF" || string(h[8:]) != "WAVE" || uint64(le.Uint32(h[4:])) != uint64(size-8) {
		return errWave
	}
	var format []byte
	var found bool
	for left := size - 12; left > 0; {
		if left < 8 {
			return errWave
		}
		if _, err := io.ReadFull(r, h[:8]); err != nil {
			return errWave
		}
		n := int64(le.Uint32(h[4:]))
		if n+n%2 > int64(left-8) {
			return errWave
		}
		left -= 8 + int(n+n%2)
		skip := n % 2
		switch string(h[:4]) {
		case "fmt ":
			if format != nil || n > 40 {
				return errWave
			}
			format = make([]byte, n)
			if _, err := io.ReadFull(r, format); err != nil {
				return errWave
			}
		case "data":
			if found || format == nil {
				return errWave
			}
			found = true
			if err := visit(format, int(n)); err != nil {
				return err
			}
		default:
			skip += n
		}
		if skip > 0 {
			if _, err := io.CopyN(io.Discard, r, skip); err != nil {
				return errWave
			}
		}
	}
	if !found {
		return errWave
	}
	return nil
}

func readWaveData(r io.Reader, format []byte, size, limit int, di bool, backingRate *int) ([][]float32, error) {
	le := binary.LittleEndian
	// Some recorders wrap even mono PCM24 in WAVE_FORMAT_EXTENSIBLE.
	// Only accept full-width PCM/float subtypes for explicitly selected recordings.
	var kind uint16
	if (di || backingRate != nil) && len(format) == 40 && le.Uint16(format) == 0xfffe {
		if le.Uint16(format[16:]) != 22 || le.Uint16(format[18:]) != le.Uint16(format[14:]) ||
			string(format[26:]) != "\x00\x00\x00\x00\x10\x00\x80\x00\x00\xaa\x00\x38\x9b\x71" {
			return nil, errWave
		}
		kind = le.Uint16(format[24:])
	} else if len(format) != 16 && !(len(format) == 18 && le.Uint16(format[16:]) == 0) {
		return nil, errWave
	} else {
		kind = le.Uint16(format)
	}
	bits := le.Uint16(format[14:])
	if !(kind == 1 && (bits == 16 || bits == 24) || kind == 3 && bits == 32) {
		return nil, errWave
	}
	width := int(bits / 8)
	channels := int(le.Uint16(format[2:]))
	stride := channels * width
	rate := le.Uint32(format[4:])
	if backingRate != nil {
		if rate != 44100 && rate != 48000 {
			return nil, errWave
		}
		*backingRate = int(rate)
		limit *= int(rate)
	}
	if (channels != 1 && (di || channels != 2)) || (backingRate == nil && rate != 48000) || le.Uint32(format[8:]) != rate*uint32(stride) || int(le.Uint16(format[12:])) != stride || size == 0 || size%stride != 0 {
		return nil, errWave
	}
	if size/stride > limit {
		return nil, fmt.Errorf("IR exceeds %d samples per channel", limit)
	}
	frames := size / stride
	planes := make([][]float32, channels)
	for c := range planes {
		planes[c] = make([]float32, frames)
	}
	raw := make([]byte, min(8192, frames)*stride)
	for base := 0; base < frames; {
		n := min(8192, frames-base)
		data := raw[:n*stride]
		if _, err := io.ReadFull(r, data); err != nil {
			return nil, errWave
		}
		for i := base; i < base+n; i++ {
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
		base += n
	}
	return planes, nil
}

// dot16 adds a nonempty FIR to 16 adjacent sums. The history must
// contain at least len(taps)+15 samples in newest-first order.
var dot16 func(sum *firSums, taps, history []float32)

type firSums [16]float64

// limit is the number of contiguous samples left in both the input
// and the ring. Only the 16-sample path requires AVX2.
func firGroup(limit int) int {
	switch {
	case limit >= 16 && dot16 != nil:
		return 16
	case limit >= 4:
		return 4
	default:
		return 1
	}
}

// add accumulates a group in newest-first order. Keeping each sum
// in float64 lets the decimator insert its center tap between calls.
func (s *firSums) add(n int, taps, h []float32) {
	switch n {
	case 16:
		dot16(s, taps, h)
	case 4:
		a, b, c, d := s[0], s[1], s[2], s[3]
		for j, k := range taps {
			v := (*[4]float32)(h[j:])
			t := float64(k)
			a += t * float64(v[0])
			b += t * float64(v[1])
			c += t * float64(v[2])
			d += t * float64(v[3])
		}
		s[0], s[1], s[2], s[3] = a, b, c, d
	case 1:
		sum := s[0]
		for j, k := range taps {
			sum += float64(k) * float64(h[j])
		}
		s[0] = sum
	}
}

type fir struct {
	sum           firSums
	tail          *fftTail
	length        int
	taps, history []float32
	pos           int
}

func newFIR(taps []float32) *fir {
	// Round only the mirrored ring so full groups can cross a tap-count
	// boundary without a scalar remainder. Never pad the filter itself.
	n := len(taps)
	if n >= 4 {
		group := firGroup(16)
		n = (n + group - 1) / group * group
	}
	return &fir{length: len(taps), taps: taps, history: make([]float32, 2*n)}
}

// Compute adjacent outputs in groups of 16 (AVX2) or four. Each sum
// keeps the original tap order. Mirror the newest inputs only after
// the group has consumed all the samples it needs from the old mirror.
func (f *fir) process(x []float32) {
	if len(f.taps) < 4 {
		f.scalar(x)
		return
	}
	n := len(f.history) / 2
	for len(x) >= 4 {
		if f.pos == 0 {
			f.pos = n
		}
		if f.pos < 4 {
			// Finish the ring before placing a group contiguously.
			m := f.pos
			f.scalar(x[:m])
			x = x[m:]
			continue
		}
		m := firGroup(min(len(x), f.pos))
		f.pos -= m
		h := f.history[f.pos : f.pos+n+m-1]
		for i, v := range x[:m] {
			h[m-1-i] = v
		}
		clear(f.sum[:m])
		f.sum.add(m, f.taps, h)
		copy(f.history[f.pos+n:], h[:m])
		for i, v := range x[:m] {
			y := f.sum[m-1-i]
			if f.tail != nil {
				y += f.tail.step(v)
			}
			x[i] = float32(y)
		}
		x = x[m:]
	}
	f.scalar(x)
}

func (f *fir) scalar(x []float32) {
	n := len(f.history) / 2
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

// ReadReference accepts a bounded native-rate clip for offline tone analysis.
// Keep stereo channels separate so opposed signals cannot cancel.
func ReadReference(path string) ([][]float32, error) {
	planes, _, err := ReadReferenceWithDigest(path)
	return planes, err
}

// ReadReferenceWithDigest pins exactly the bytes decoded for a local selection.
func ReadReferenceWithDigest(path string) ([][]float32, [32]byte, error) {
	const seconds = 30
	invalid := errors.New("Use a 48 kHz mono or stereo WAV from 250 ms to 30 seconds (PCM16, PCM24 or float32)")
	data, err := readAsset(path, 8*seconds*48000+65536, invalid)
	if err != nil {
		return nil, [32]byte{}, invalid
	}
	channels, rate, err := DecodeBacking(data, seconds)
	if err != nil || rate != 48000 || len(channels[0]) < rate/4 {
		return nil, [32]byte{}, invalid
	}
	return channels, sha256.Sum256(data), nil
}

// ReadDI accepts an explicitly selected dry guitar take. Reject stereo
// (including final mix recordings) rather than guessing a capture channel.
func ReadDI(path string) ([]float32, error) {
	dry, _, err := ReadDIWithDigest(path)
	return dry, err
}

// ReadDIWithDigest hashes the exact bytes decoded for an offline render.
func ReadDIWithDigest(path string) ([]float32, [32]byte, error) {
	const frames = 30 * 48000
	data, err := readAsset(path, 4*frames+65536, errors.New("Dry WAV too large (30 seconds maximum)"))
	if err != nil {
		return nil, [32]byte{}, err
	}
	channels, err := decodeSamples(data, frames, true)
	if err != nil || len(channels) != 1 {
		return nil, [32]byte{}, errors.New("Use a 48 kHz mono dry WAV up to 30 seconds (PCM16, PCM24 or float32)")
	}
	return channels[0], sha256.Sum256(data), nil
}
