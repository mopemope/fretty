package main

import (
	"flag"
	"fmt"
	"io"
	"math"

	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/riff"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

func compareRigs(args []string, w, stderr io.Writer) int {
	flags := flag.NewFlagSet("rig compare", flag.ContinueOnError)
	flags.SetOutput(stderr)
	var file string
	flags.Func("dry", "mono WAV", func(path string) error {
		if path == "" || file != "" {
			return fmt.Errorf("Specify one dry WAV")
		}
		file = path
		return nil
	})
	factor := flags.String("oversample", "all", "1, 2, 4 or all")
	var scale *float64
	flags.Func("full-scale-dbu", "input reference", func(v string) error {
		var err error
		scale, err = fullScale(v)
		return err
	})
	if err := flags.Parse(args); err != nil {
		return 2
	}
	factors := map[string][]int{"1": {1}, "2": {2}, "4": {4}, "all": {1, 2, 4}}[*factor]
	if len(factors) == 0 || flags.NArg() == 0 {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cfg, err := optionalConfig("")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	var dry []float32
	source := "extended riff"
	if file != "" {
		dry, err = dsp.ReadDI(file)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		source = "dry WAV"
	} else {
		dry = riff.Extended()
	}
	var rows []toneplan.Comparison
	var names []string
	for _, path := range flags.Args() {
		p, err := cfg.LoadRig(path)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if scale != nil {
			p.Rig.FullScale = scale
		}
		group, err := toneplan.CompareRig(p, dry, cfg.Audio.AutoNAMDBu, factors)
		if err != nil {
			fmt.Fprintf(stderr, "%q: %v\n", path, err)
			return 1
		}
		rows = append(rows, group...)
		for range group {
			names = append(names, path)
		}
	}
	toneplan.MatchLoudness(rows)
	fmt.Fprintf(w, "Offline · %s · %d frames at 48 kHz · no device room\n", source, len(dry))
	fmt.Fprintln(w, "NAM  delay    LUFS    dBTP    RMS L/R          clips L/R   Δ prev    trim     Rig")
	for i, r := range rows {
		fmt.Fprintf(w, "%dx %6d %7s %7.2f  %7.4f/%-7.4f  %4d/%-4d %8s %8s   %q\n", r.Factor, r.Delay, metric(r.LUFS), 20*math.Log10(r.TruePeak), r.Left.RMS, r.Right.RMS, r.Left.Clips, r.Right.Clips, metric(r.DifferenceDB), metric(r.Trim), names[i])
	}
	fmt.Fprintln(w, "Delay in samples · Δ vs previous factor (dB) · trim suggestion (dB), not applied")
	return 0
}

func metric(v *float64) string {
	if v == nil {
		return "n/a"
	}
	if math.Abs(*v) < .005 {
		return "0.00"
	}
	return fmt.Sprintf("%.2f", *v)
}
