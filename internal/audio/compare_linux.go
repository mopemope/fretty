//go:build cgo

package audio

import (
	"context"
	"encoding/binary"
	"fmt"
	"math"
	"path/filepath"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/riff"
	"github.com/mopemope/fretty/internal/tui"
)

// Render sequentially before opening playback. The callback only reads the
// two aligned loops, never model state or a capture device.
func prepareComparison(ctx context.Context, cfg config.Config) (riffSource, *tui.Comparison, error) {
	if err := ctx.Err(); err != nil {
		return nil, nil, err
	}
	if cfg.ReampDI != "" {
		return prepareReamp(ctx, cfg)
	}
	paths, factors := cfg.Compare, cfg.CompareFactors
	extended, matchRMS := cfg.ExtendedRiff, cfg.MatchRMS
	names := paths
	var builder dsp.RigBuilder
	var rig *dsp.Rig
	if factors != [2]int{} {
		if paths[0] != paths[1] || factors[0] == factors[1] {
			return nil, nil, fmt.Errorf("Factor comparison requires one capture and two distinct factors")
		}
		// Reopening the path for a second factor must not change the capture.
		p, err := library.Pin(config.Preset{Rig: &dsp.Rig{Blocks: []dsp.Block{{ID: "nam", Kind: "nam", File: paths[0], Mix: 1}}}})
		if err != nil {
			return nil, nil, err
		}
		rig = p.Rig
		matchRMS = true
	}
	var dry []float32
	if extended {
		dry = riff.Extended()
	} else {
		dry = dryRiff()
	}
	var tracks [2][]float32
	var peak, level [2]float64
	for i, path := range paths {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		var model *dsp.Mono
		var err error
		if rig == nil {
			model, err = dsp.LoadNAM(path)
		} else {
			model, err = builder.PrepareFactor(*rig, factors[i])
			names[i] = filepath.Base(path)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("Model %d %q: %w", i+1, path, err)
		}
		model.SetMuted(false)
		// Missing input is silence. Flush the fixed FIR delay at the end
		// before trimming the start, so the loops stay sample-aligned.
		delay := model.OversampleDelay()
		track := make([]float32, len(dry)+delay)
		for j := 0; j < len(track); j += 512 {
			if err := ctx.Err(); err != nil {
				return nil, nil, err
			}
			end := min(j+512, len(track))
			if !model.Process(track[j:end], dry[min(j, len(dry)):min(end, len(dry))]) {
				return nil, nil, fmt.Errorf("Model %d %q: %w", i+1, path, errInference)
			}
		}
		track = track[delay:]
		if matchRMS {
			// Measure before the loop fade. A DC-only capture has no
			// musical level to match and must not silence its partner.
			var mean, squares float64
			for j, v := range track {
				d := float64(v) - mean
				mean += d / float64(j+1)
				squares += d * (float64(v) - mean)
			}
			if squares <= 0 {
				return nil, nil, fmt.Errorf("Model %d has no AC signal to match", i+1)
			}
			level[i] = math.Sqrt(squares / float64(len(track)))
		}
		// Suppress a discontinuity at the loop seam, including DC offsets.
		const edge = 240
		for j, x := range track {
			track[j] = x * (float32(min(j, len(track)-1-j, edge)) / edge)
			peak[i] = max(peak[i], math.Abs(float64(track[j])))
		}
		tracks[i] = track
	}
	// Keep the original level difference unless RMS matching was requested.
	// Neither mode can boost a track or exceed unity at a loop peak.
	controls := &tui.Comparison{Names: names, Factors: factors, Extended: extended, Matched: matchRMS}
	common := max(1, peak[0], peak[1])
	controls.TrimDB = 20 * math.Log10(1/common)
	target := min(level[0]/max(1, peak[0]), level[1]/max(1, peak[1]))
	for i, track := range tracks {
		divisor := common
		if matchRMS {
			divisor = max(1, peak[i], level[i]/target)
			controls.MatchDB[i] = 20 * math.Log10(1/divisor)
		}
		if divisor > 1 {
			for j, x := range track {
				track[j] = float32(float64(x) / divisor)
			}
		}
	}
	return func(r *route) malgo.DataProc { return comparisonCallback(r, controls, tracks) }, controls, nil
}

func comparisonCallback(r *route, c *tui.Comparison, tracks [2][]float32) malgo.DataProc {
	return stereoComparison(r, c, [2][2][]float32{{tracks[0], tracks[0]}, {tracks[1], tracks[1]}})
}

func stereoComparison(r *route, c *tui.Comparison, tracks [2][2][]float32) malgo.DataProc {
	pos, mix := 0, 0
	var played uint64
	mono := r.active.Load()
	return func(out, _ []byte, frames uint32) {
		if frames > uint32(len(r.scratch)) || len(out) != int(frames)*8 {
			clear(out)
			r.fault.CompareAndSwap(0, faultBuffer)
			return
		}
		// Snapshot before testing mute. A rapid mute/select/unmute can
		// otherwise consume the restart while this block is being mixed.
		generation := c.Generation.Load()
		match := c.Match.Load()
		loops, heard := tracks, &c.Heard
		if match != nil {
			loops, heard = match.Tracks, &match.Heard
		}
		if mono.Muted() || r.halted() || frames == 0 || len(loops[0][0]) == 0 {
			clear(out)
			return
		}
		target := 0
		if c.Second.Load() {
			target = overlapSamples
		}
		if generation != played {
			pos, mix = 0, target
		}
		// Count only complete blocks on one side, never a crossfade.
		steady := mix == target
		pos, mix = r.mixLoops(loops, pos, mix, target, int(frames))
		peaks := mono.ApplyPlaybackGain(r.scratch[:frames], r.right[:frames])
		for i := range int(frames) {
			binary.NativeEndian.PutUint32(out[i*8:], math.Float32bits(r.scratch[i]))
			binary.NativeEndian.PutUint32(out[i*8+4:], math.Float32bits(r.right[i]))
		}
		if r.halted() || mono.Muted() || c.Generation.Load() != generation || c.Match.Load() != match {
			clear(out)
			return
		}
		if c.Blind && c.Loudness && steady && peaks.Output > 0 {
			side := 0
			if target != 0 {
				side = 1
			}
			if heard[side].Load() < tui.ProfileFrames {
				heard[side].Add(frames)
			}
		}
		mono.PublishPeaks(peaks)
		played = generation
		c.Frame.Store(uint32(pos))
	}
}

func (r *route) mixLoops(tracks [2][2][]float32, pos, mix, target, n int) (int, int) {
	for i := range n {
		if mix < target {
			mix++
		} else if mix > target {
			mix--
		}
		t := float64(mix) / overlapSamples
		r.scratch[i] = float32((1-t)*float64(tracks[0][0][pos]) + t*float64(tracks[1][0][pos]))
		r.right[i] = float32((1-t)*float64(tracks[0][1][pos]) + t*float64(tracks[1][1][pos]))
		pos++
		if pos == len(tracks[0][0]) {
			pos = 0
		}
	}
	return pos, mix
}
