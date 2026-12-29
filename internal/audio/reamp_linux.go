//go:build cgo

package audio

import (
	"context"
	"crypto/rand"
	"fmt"
	"io"
	"os"
	"slices"

	"github.com/gen2brain/malgo"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
	"github.com/mopemope/fretty/internal/tui"
)

func readReampDI(cfg config.Config) ([]float32, error) {
	if cfg.ReampTailMS < 0 || cfg.ReampTailMS > toneplan.MaxTailMS {
		return nil, fmt.Errorf("Invalid DI tail")
	}
	dry, err := dsp.ReadDI(cfg.ReampDI)
	if err != nil {
		return nil, err
	}
	if cfg.ReampTailMS > 0 {
		if len(dry) < 480 && cfg.Compare == [2]string{} {
			return nil, fmt.Errorf("Use at least 10 ms of DI audio")
		}
		dry = append(dry, make([]float32, cfg.ReampTailMS*48)...)
	}
	return dry, nil
}

func prepareReamp(ctx context.Context, cfg config.Config) (riffSource, *tui.Comparison, error) {
	dry, err := readReampDI(cfg)
	if err != nil {
		return nil, nil, err
	}
	c := &tui.Comparison{Names: cfg.Compare, LoopFrames: len(dry), Blind: cfg.Blind, Loudness: cfg.MatchLoudness}
	count := 2
	if c.Names[1] == "" {
		if c.Blind || c.Loudness {
			return nil, nil, fmt.Errorf("Two Rigs required for comparison")
		}
		count = 1
	}
	var tracks [2][2][]float32
	var rows [2]toneplan.Comparison
	bpm := cfg.ReampBPM
	for i, path := range c.Names[:count] {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		p, err := cfg.LoadRig(path)
		if err != nil {
			return nil, nil, err
		}
		if d := p.Rig.FX.Delay; bpm == 0 && d.Enabled && d.Sync != "" {
			click, err := library.LoadClick(cfg.OutputDB)
			if err != nil {
				return nil, nil, fmt.Errorf("Load rhythm for synced delay: %w", err)
			}
			bpm = click.BPM
		}
		tracks[i], rows[i], err = toneplan.RenderLoop(ctx, p, dry, cfg.Audio.AutoNAMDBu, bpm)
		if err != nil {
			return nil, nil, fmt.Errorf("Rig %q: %w", path, err)
		}
	}
	if bpm == 0 {
		bpm = 120
	}
	c.BPM = bpm
	return finishReamp(c, tracks, rows, count)
}

// RunReamp only consumes previously measured buffers. No capture, MIDI,
// recorder or live Rig is attached to this playback-only stream.
func RunReamp(ctx context.Context, a config.Audio, in *os.File, w io.Writer, s toneplan.Reamp, blind, match bool) error {
	source, c, err := selectedReamp(s, blind, match)
	if err != nil {
		return err
	}
	return serveStream(ctx, config.Config{Audio: a, Riff: true}, in, w, true, nil, nil, nil, open, nil, nil, source, c)
}

func selectedReamp(s toneplan.Reamp, blind, match bool) (riffSource, *tui.Comparison, error) {
	if s.Rigs[0] == nil || s.Rigs[1] == nil && (blind || match) {
		return nil, nil, fmt.Errorf("Check Rig selection")
	}
	c := &tui.Comparison{LoopFrames: s.Pair.DI.Frames, BPM: s.BPM, Blind: blind, Loudness: match}
	var tracks [2][2][]float32
	var rows [2]toneplan.Comparison
	count := 0
	for i, loop := range s.Rigs {
		if loop == nil {
			break
		}
		c.Names[i], rows[i] = loop.Name, loop.Row
		for j, ch := range loop.Audio {
			if len(ch) != c.LoopFrames || c.LoopFrames <= 0 {
				return nil, nil, fmt.Errorf("Invalid loop")
			}
			// Trim is destructive. Keep the original A for later comparisons.
			tracks[i][j] = slices.Clone(ch)
		}
		count++
	}
	return finishReamp(c, tracks, rows, count)
}

func finishReamp(c *tui.Comparison, tracks [2][2][]float32, rows [2]toneplan.Comparison, count int) (riffSource, *tui.Comparison, error) {
	var err error
	c.TrimDB, c.MatchDB, err = toneplan.TrimLoops(tracks, rows, c.Loudness)
	if err != nil {
		return nil, nil, err
	}
	if count == 1 {
		tracks[1] = tracks[0]
	}
	if c.Blind {
		var coin [1]byte
		rand.Read(coin[:])
		if coin[0]&1 != 0 {
			tracks[0], tracks[1] = tracks[1], tracks[0]
			c.Names[0], c.Names[1] = c.Names[1], c.Names[0]
			c.MatchDB[0], c.MatchDB[1] = c.MatchDB[1], c.MatchDB[0]
		}
	}
	// Extract only after randomization so the stored direction follows
	// the actual buttons, independent of the original argument order.
	if c.Blind && c.Loudness {
		c.VoteA = toneplan.BlindVote(tracks)
	}
	return func(r *route) malgo.DataProc { return stereoComparison(r, c, tracks) }, c, nil
}

// RunDIEditor reuses a checked picker snapshot without reopening the WAV.
func RunDIEditor(ctx context.Context, cfg config.Config, in *os.File, w io.Writer, s toneplan.Reamp) error {
	preset, dry, err := s.EditSource()
	if err != nil {
		return err
	}
	cfg.Preset, cfg.Riff, cfg.ReampDI = preset, true, s.Pair.DI.Path
	click := library.DefaultClick(cfg.OutputDB)
	click.BPM = s.BPM
	return runAmp(ctx, cfg, in, w, nil, nil, open, &click, dry)
}
