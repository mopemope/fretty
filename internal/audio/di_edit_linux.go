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
			if r.halted() || frames == 0 {
				clear(out)
				return
			}
			preview := di.Preview.Load()
			target := 0
			if preview != nil {
				if mono.Muted() {
					clear(out)
					return
				}
				if preview.Second.Load() {
					target = overlapSamples
				}
			}
			if generation != played {
				pos, mix = 0, target
			}
			n := int(frames)
			var peaks dsp.Peaks
			if preview == nil {
				const edge = 240
				next := pos
				for i := range n {
					x := di.Dry[next] * (float32(min(next, len(di.Dry)-1-next, edge)) / edge)
					r.scratch[i] = x
					peaks.Input = max(peaks.Input, float32(math.Abs(float64(x))))
					next++
					if next == len(di.Dry) {
						next = 0
					}
				}
				if !r.processDI(mono, di, generation, n) {
					clear(out)
					return
				}
				pos = next
			} else {
				for i := range n {
					peaks.Input = max(peaks.Input, float32(math.Abs(float64(di.Dry[(pos+i)%len(di.Dry)]))))
				}
				pos, mix = r.mixLoops(preview.Tracks, pos, mix, target, n)
			}
			for i := range n {
				l, right := r.scratch[i], r.right[i]
				peaks.Output = max(peaks.Output, float32(math.Abs(float64(l))), float32(math.Abs(float64(right))))
				binary.NativeEndian.PutUint32(out[i*8:], math.Float32bits(l*monitor))
				binary.NativeEndian.PutUint32(out[i*8+4:], math.Float32bits(right*monitor))
			}
			if r.halted() || mono.Muted() || generation != di.Generation.Load() || di.Preview.Load() != preview {
				clear(out)
				return
			}
			mono.PublishPeaks(peaks)
			played = generation
			di.Frame.Store(uint32(pos))
		}
	}
}

// Pin transport before checking the staged DI. A quick mute/unmute must
// never seed the next pass with samples from the previous cursor. Even
// discarded blocks advance the live NAM and gate with silence.
func (r *route) processDI(mono *dsp.Mono, di *tui.DILoop, generation uint64, n int) bool {
	play := mono.BeginPlayback()
	left := r.scratch[:n]
	discard := mono.Muted() || di.Generation.Load() != generation || di.Preview.Load() != nil
	if discard {
		clear(left)
	}
	ok, muted := play.ProcessStereoGeneration(left, r.right[:n], left, mono.Generation())
	if !ok {
		r.fault.CompareAndSwap(0, faultInference)
	}
	return ok && !muted && !discard
}
