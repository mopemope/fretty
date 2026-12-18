//go:build cgo

package audio

import (
	"context"
	"errors"
	"io"
	"os"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/tui"
)

// Only a failure returned directly by open is eligible for rollback.
type ampOpenError struct{ error }

func (e *ampOpenError) Unwrap() error { return e.error }

func runAmp(ctx context.Context, cfg config.Config, in *os.File, w io.Writer, d *diagnostics, mono *dsp.Mono, start openStream) error {
	port := &tui.AmpPort{Dir: cfg.ModelDir, BPM: 120}
	if d != nil || cfg.Oversample {
		if d != nil {
			port.Disabled = "--diagnostics"
		}
		if cfg.Oversample {
			port.Disabled += " --oversample 2"
		}
		return runStream(ctx, cfg, in, w, true, d, nil, mono, start, port)
	}
	if mono == nil {
		var err error
		mono, err = prepare(cfg.Preset)
		if err != nil {
			return err
		}
	}
	port.Prepare = func(p config.Preset, hash string) (*dsp.Mono, error) {
		if p.ModelFile == "" {
			return prepare(p)
		}
		return prepareCapture(p, hash, true)
	}
	var previous *dsp.Mono
	var old config.Preset
	var failed error
	for ctx.Err() == nil {
		port.Next = nil
		err := runStream(ctx, cfg, in, w, true, nil, nil, mono, start, port)
		if err != nil {
			if failed != nil {
				return errors.Join(failed, err)
			}
			if _, opening := err.(*ampOpenError); !opening || previous == nil || ctx.Err() != nil {
				return err
			}
			failed = err
			cfg.Preset = old
			if old.ModelFile == "" {
				mono, err = prepare(old)
			} else {
				mono, err = previous.RestartNAM()
			}
			if err != nil {
				return errors.Join(failed, err)
			}
			mono.SetGains(old.InputDB, old.OutputDB)
			mono.SetBypass(previous.Bypassed())
			previous = nil
			port.Notice = "Open failed · restored muted"
			continue
		}
		if port.Next == nil || ctx.Err() != nil {
			return nil
		}
		// runStream has joined the callback. Preserve the targets captured by
		// the panel, even if a gain ramp had not reached them yet.
		previous, old = mono, cfg.Preset
		old.InputDB, old.OutputDB = port.Next.Preset.InputDB, port.Next.Preset.OutputDB
		cfg.Preset, mono = port.Next.Preset, port.Next.Mono
		port.BPM, port.Notice, failed = port.Next.BPM, "", nil
	}
	return nil
}
