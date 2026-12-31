package main

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/toneplan"
)

func printTail(w io.Writer, row toneplan.Comparison, ms int) {
	if row.ProbeFrames > 0 {
		warning := ""
		if row.BeyondPeak >= .001 {
			warning = " · audio beyond render end, check for cut repeats"
		}
		fmt.Fprintf(w, "  Beyond +%d ms · next %.2f ms (%d frames) · %.2f dBFS%s\n", ms, float64(row.ProbeFrames)/48, row.ProbeFrames, 20*math.Log10(row.BeyondPeak), warning)
	}
	tail := row.Tail
	if tail == nil {
		return
	}
	warning := ""
	if tail.EndPeak >= .001 {
		warning = " · audio at end, consider a longer tail"
	}
	fmt.Fprintf(w, "  Tail +%d ms · %.2f dBTP · clips %d · last %d ms %.2f dBFS · full %.2f dBTP%s\n", ms, 20*math.Log10(tail.TruePeak), tail.Clips, min(ms, 50), 20*math.Log10(tail.EndPeak), 20*math.Log10(tail.FullPeak), warning)
}

func renderWAV(w io.Writer, cfg config.Config, dryPath, rigPath, output string, scale *float64, factor, bpm, tailMS int) error {
	dry, hash, err := dsp.ReadDIWithDigest(dryPath)
	if err != nil {
		return err
	}
	p, err := cfg.LoadRig(rigPath)
	if err != nil {
		return err
	}
	p, err = library.Pin(p)
	if err != nil {
		return err
	}
	p.Rig.FullScale = scale
	r, err := toneplan.RenderRig(context.Background(), p, dry, cfg.Audio.AutoNAMDBu, factor, bpm, tailMS)
	if err != nil {
		return err
	}
	var report bytes.Buffer
	fmt.Fprintf(&report, "Offline · stereo float32 48 kHz · %d frames · %d BPM · %dx · %d samples compensated\n", len(r.Audio[0]), bpm, r.Factor, r.Delay)
	fmt.Fprintf(&report, "Rig %q · IN %+d dB · OUT %+d dB · no monitor trim, device room or loop fades\n", p.Name, p.InputDB, p.OutputDB)
	if r.InputTrim != "" {
		fmt.Fprintln(&report, "Stage 1 IN", r.InputTrim)
	}
	for i, adj := range r.Corrections {
		b := p.Rig.Blocks[i]
		if b.Calibrate || b.Normalize || b.SendCalibrated || adj.Input != 0 || adj.Output != 0 {
			fmt.Fprintf(&report, "Stage %d correction IN %+.2f / OUT %+.2f dB\n", i+1, adj.Input, adj.Output)
		}
	}
	fmt.Fprintf(&report, "DI %d frames · %s LUFS · %.2f dBTP · clips L/R %d/%d\n", len(dry), metric(r.LUFS), 20*math.Log10(r.TruePeak), r.Left.Clips, r.Right.Clips)
	printTail(&report, r.Comparison, tailMS)
	if _, err := report.WriteTo(w); err != nil {
		return err
	}
	if output == "" {
		_, err := fmt.Fprintln(w, "Preview only · add --out NEW.wav to write")
		return err
	}
	err = recording.ExportStereo(output, r.Audio, func() error {
		if _, latest, err := dsp.ReadDIWithDigest(dryPath); err != nil || latest != hash {
			return fmt.Errorf("DI changed during render")
		}
		if current, err := cfg.LoadRig(rigPath); err != nil || current.RigHash != p.RigHash || current.RigPath != p.RigPath {
			return fmt.Errorf("Rig changed during render")
		}
		if _, err := library.Pin(p); err != nil {
			return fmt.Errorf("Rig assets changed during render: %w", err)
		}
		return nil
	})
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "Saved %q\n", output); err != nil {
		return fmt.Errorf("Saved %q but could not write confirmation: %w", output, err)
	}
	return nil
}
