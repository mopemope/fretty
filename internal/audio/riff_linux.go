//go:build cgo

package audio

import (
	"encoding/binary"
	"math"
	"unsafe"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
)

type riffSource func(*route) malgo.DataProc

func riffDevice(a config.Audio, out *malgo.DeviceID) malgo.DeviceConfig {
	cfg := malgo.DefaultDeviceConfig(malgo.Playback)
	cfg.SampleRate = uint32(a.SampleRateHz)
	cfg.PeriodSizeInFrames = uint32(a.BlockFrames)
	cfg.Playback.DeviceID = unsafe.Pointer(out)
	cfg.Playback.Format = malgo.FormatF32
	cfg.Playback.Channels = 2
	return cfg
}

// Synthesize a two-bar dry guitar part once, before device initialization.
// Each eighth note lasts 250 ms at 120 bpm. Negative frets are rests.
func dryRiff() []float32 {
	frets := [...]int{0, 0, 3, 0, 5, -1, 3, 2, 0, 0, 7, 5, 3, 2, 0, -1}
	const step = 48000 / 4
	buf := make([]float32, len(frets)*step)
	for beat, fret := range frets {
		if fret < 0 {
			continue
		}
		hz := 82.4069 * math.Exp2(float64(fret)/12)
		decay := 7.0
		if beat%2 == 1 {
			decay = 20
		}
		for i := range step {
			t := float64(i) / 48000
			phase := 2 * math.Pi * hz * t
			env := min(1, t*1000, float64(step-1-i)/480) * math.Exp(-decay*t)
			x := math.Sin(phase) + .45*math.Sin(2*phase) + .23*math.Sin(3*phase) + .15*math.Sin(5*phase)
			buf[beat*step+i] = float32(.075 * env * x)
		}
	}
	return buf
}

// Only the playback callback advances the cursor. Duplicate the prefix so a
// block crossing the loop boundary is still a contiguous mono input slice.
func riffCallback(r *route) malgo.DataProc {
	// The SC20 preset measures -23.8 LUFS dry and -16.4 LUFS wet over one loop.
	r.active.Load().SetBypassGainDB(7.4)
	dry := dryRiff()
	loop := make([]byte, len(dry)*4, (len(dry)+len(r.scratch))*4)
	for i, x := range dry {
		binary.NativeEndian.PutUint32(loop[i*4:], math.Float32bits(x))
	}
	size := len(loop)
	loop = append(loop, loop[:len(r.scratch)*4]...)
	pos := 0
	return func(out, _ []byte, frames uint32) {
		if frames > uint32(len(r.scratch)) {
			r.data(out, nil, frames)
			return
		}
		end := pos + int(frames)*4
		r.data(out, loop[pos:end], frames)
		pos = end % size
	}
}
