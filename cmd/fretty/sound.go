package main

import (
	"context"
	"fmt"
	"io"
	"math"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/toneplan"
)

func checkSound(w io.Writer, p config.Preset, m *dsp.Mono) error {
	fmt.Fprintln(w, "Offline · extended riff · 48 kHz · 1x · no device room")
	if label := m.InputTrimLabel(); label != "" {
		fmt.Fprintln(w, "Stage 1 IN", label)
	} else {
		fmt.Fprintln(w, "Auto trim unavailable (no serial NAM at stage 1)")
	}
	fmt.Fprintln(w, p.Rig.CabinetLabel(m.Settings()))
	for i, b := range p.Rig.Blocks {
		checks, err := b.CheckCab()
		if err != nil {
			return fmt.Errorf("Stage %d: %w", i+1, err)
		}
		for ch, c := range checks {
			channel := "mono"
			if len(checks) == 2 {
				channel = []string{"L", "R"}[ch]
			}
			fmt.Fprintf(w, "Stage %d Cab %s · Mix %.1f%%", i+1, channel, 100*b.Mix)
			if b.Bypass {
				fmt.Fprint(w, " (bypassed)")
			}
			if c.Polarity == 0 {
				fmt.Fprintln(w, " · silent IR")
				continue
			}
			fmt.Fprintf(w, " · onset %d samples (polarity %+d)", c.Onset, c.Polarity)
			if !b.Bypass && b.Mix > 0 && b.Mix < 1 {
				if c.LossDB <= -3 {
					fmt.Fprintf(w, " · Mix cancellation %.1f dB at %d Hz", c.LossDB, c.Hz)
				} else {
					fmt.Fprint(w, " · Mix cancellation under 3 dB")
				}
			}
			fmt.Fprintln(w)
		}
	}
	v, bands := toneplan.MeasureRigBands(context.Background(), m)
	if v.Code != "ok" && v.Code != "silent" {
		return fmt.Errorf("Rig measurement failed (%s)", v.Code)
	}
	fmt.Fprintf(w, "Peak L/R %.5g %.5g · clips %d/%d · RMS L/R %.5g %.5g\n", v.Left.Peak, v.Right.Peak, v.Left.Clips, v.Right.Clips, v.Left.RMS, v.Right.RMS)
	fmt.Fprintf(w, "Integrated %s LUFS · true peak %.2f dBTP\n", metric(v.LUFS), 20*math.Log10(v.TruePeak))
	corr := "n/a"
	if v.Correlation != nil {
		corr = fmt.Sprintf("%+.4f", *v.Correlation)
	}
	fmt.Fprintf(w, "L/R correlation %s · mono RMS %.5g", corr, v.MonoRMS)
	if db := v.MonoDB(); db != nil {
		fmt.Fprintf(w, " (%+.2f dB)", *db)
	}
	fmt.Fprintln(w)
	fmt.Fprint(w, "Mono by band (Hz / dB)")
	for _, b := range bands {
		fmt.Fprintf(w, " · %d–%d %s", b.Low, b.High, metric(b.DB))
	}
	fmt.Fprintln(w)
	if i := bands.Deepest(); i >= 0 && *bands[i].DB <= -.005 {
		fmt.Fprintf(w, "Deepest mono loss %d–%d Hz · %s dB\n", bands[i].Low, bands[i].High, metric(bands[i].DB))
	}
	fmt.Fprintln(w, "RMS          first 50ms   last 50ms         low         mid        high")
	for _, s := range v.Sections {
		fmt.Fprintf(w, "%-11s %11.4g %11.4g %11.4g %11.4g %11.4g\n", s.Name, s.First, s.Last, s.Bands[0], s.Bands[1], s.Bands[2])
		if s.Name == "silence" {
			fmt.Fprintf(w, "Rest mean L/R %+.5g %+.5g · AC RMS %.5g\n", s.Mean[0], s.Mean[1], s.AC)
		}
	}
	return nil
}
