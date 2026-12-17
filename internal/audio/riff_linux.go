//go:build cgo

package audio

import (
	"encoding/binary"
	"math"
	"unsafe"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/riff"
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

func dryRiff() []float32 { return riff.Dry() }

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
