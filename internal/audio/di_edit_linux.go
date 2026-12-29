//go:build cgo

package audio

import (
	"encoding/binary"
	"math"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/tui"
)

// Only the callback owns pos and mix. Neither monitor attenuation nor
// comparison trims are applied to the edited Rig or its gain memories.
func editSource(di *tui.DILoop) riffSource {
	return func(r *route) malgo.DataProc {
		input := make([]byte, len(r.scratch)*4)
		mono := r.active.Load()
		di.Frame.Store(0)
		pos, mix := 0, 0
		var played uint64
		const monitor = 0.12589254117941673 // -18 dB
		return func(out, _ []byte, frames uint32) {
			if frames > uint32(len(r.scratch)) || len(out) != int(frames)*8 {
				clear(out)
				r.fault.CompareAndSwap(0, faultBuffer)
				return
			}
			generation := di.Generation.Load()
			if mono.Muted() || r.halted() || frames == 0 {
				clear(out)
				return
			}
			preview := di.Preview.Load()
			target := 0
			if preview != nil && preview.Second.Load() {
				target = overlapSamples
			}
			if generation != played {
				pos, mix = 0, target
			}
			n := int(frames)
			var peaks dsp.Peaks
			if preview == nil {
				const edge = 240
				for i := range n {
					x := di.Dry[pos] * (float32(min(pos, len(di.Dry)-1-pos, edge)) / edge)
					binary.NativeEndian.PutUint32(input[i*4:], math.Float32bits(x))
					pos++
					if pos == len(di.Dry) {
						pos = 0
					}
				}
				if ok, muted := r.process(out, input[:n*4], frames); !ok || muted {
					clear(out)
					return
				}
			} else {
				for i := range n {
					peaks.Input = max(peaks.Input, float32(math.Abs(float64(di.Dry[(pos+i)%len(di.Dry)]))))
				}
				pos, mix = r.mixLoops(preview.Tracks, pos, mix, target, n)
			}
			for i := range n {
				l, right := r.scratch[i], r.right[i]
				if preview != nil {
					peaks.Output = max(peaks.Output, float32(math.Abs(float64(l))), float32(math.Abs(float64(right))))
				}
				binary.NativeEndian.PutUint32(out[i*8:], math.Float32bits(l*monitor))
				binary.NativeEndian.PutUint32(out[i*8+4:], math.Float32bits(right*monitor))
			}
			if r.halted() || mono.Muted() || generation != di.Generation.Load() || di.Preview.Load() != preview {
				clear(out)
				return
			}
			if preview != nil {
				mono.PublishPeaks(peaks)
			}
			played = generation
			di.Frame.Store(uint32(pos))
		}
	}
}
