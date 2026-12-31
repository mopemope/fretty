package main

import (
	"bufio"
	"flag"
	"fmt"
	"io"
	"math"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/riff"
	"github.com/mopemope/fretty/internal/toneplan"
)

func parseBPM(value string) (int, error) {
	n, err := strconv.Atoi(value)
	if err != nil || n < dsp.MinBPM || n > dsp.MaxBPM {
		return 0, fmt.Errorf("Set --bpm from %d to %d", dsp.MinBPM, dsp.MaxBPM)
	}
	return n, nil
}

func comparisonInput(file string) ([]float32, string, error) {
	if file == "" {
		return riff.Extended(), "extended riff", nil
	}
	dry, err := dsp.ReadDI(file)
	return dry, "dry WAV", err
}

func parseTailMS(v string) (int, error) {
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 || n > toneplan.MaxTailMS {
		return 0, fmt.Errorf("Set --tail-ms from 0 to %d", toneplan.MaxTailMS)
	}
	return n, nil
}

func compareRigs(command string, args []string, w, stderr io.Writer) int {
	flags := flag.NewFlagSet("rig "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	var bpm int
	flags.Func("bpm", "Delay sync tempo", func(value string) error {
		if bpm != 0 {
			return fmt.Errorf("Specify --bpm once")
		}
		var err error
		bpm, err = parseBPM(value)
		return err
	})
	var file string
	flags.Func("dry", "mono WAV", func(path string) error {
		if path == "" || file != "" {
			return fmt.Errorf("Specify one dry WAV")
		}
		file = path
		return nil
	})
	tailMS := -1
	flags.Func("tail-ms", "Extra silence in ms", func(v string) error {
		if tailMS >= 0 {
			return fmt.Errorf("Specify --tail-ms once")
		}
		var err error
		tailMS, err = parseTailMS(v)
		return err
	})
	defaultFactor := "all"
	var output string
	if command == "render" {
		defaultFactor = "1"
		flags.Func("out", "New stereo float32 WAV", func(path string) error {
			if path == "" || output != "" || !strings.EqualFold(filepath.Ext(path), ".wav") || strings.HasPrefix(path, "--") {
				return fmt.Errorf("Specify one new .wav path")
			}
			output = path
			return nil
		})
	}
	var factor string
	flags.Func("oversample", "NAM oversampling factor", func(v string) error {
		if factor != "" || v == "" {
			return fmt.Errorf("Specify one --oversample value")
		}
		factor = v
		return nil
	})
	var scale *float64
	flags.Func("full-scale-dbu", "input reference", func(v string) error {
		if scale != nil {
			return fmt.Errorf("Specify --full-scale-dbu once")
		}
		var err error
		scale, err = fullScale(v)
		return err
	})
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if bpm == 0 {
		bpm = 120
	}
	if factor == "" {
		factor = defaultFactor
	}
	factors := map[string][]int{"1": {1}, "2": {2}, "4": {4}, "all": {1, 2, 4}}[factor]
	tailMS = max(tailMS, 0)
	if len(factors) == 0 || flags.NArg() == 0 || command == "render" && (file == "" || flags.NArg() != 1 || len(factors) != 1) {
		fmt.Fprint(stderr, usage)
		return 2
	}
	cfg, err := optionalConfig("")
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if command == "render" {
		if err := renderWAV(w, cfg, file, flags.Arg(0), output, scale, factors[0], bpm, tailMS); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	dry, source, err := comparisonInput(file)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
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
		group, err := toneplan.CompareRigWithTail(p, dry, cfg.Audio.AutoNAMDBu, factors, bpm, tailMS)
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
	report := bufio.NewWriter(w)
	fmt.Fprintf(report, "Offline · %s · %d frames at 48 kHz · %d BPM · no device room\n", source, len(dry), bpm)
	fmt.Fprintln(report, "NAM  delay    LUFS    dBTP    RMS L/R          clips L/R   Δ prev    trim     Rig")
	for i, r := range rows {
		fmt.Fprintf(report, "%dx %6d %7s %7.2f  %7.4f/%-7.4f  %4d/%-4d %8s %8s   %q\n", r.Factor, r.Delay, metric(r.LUFS), 20*math.Log10(r.TruePeak), r.Left.RMS, r.Right.RMS, r.Left.Clips, r.Right.Clips, metric(r.DifferenceDB), metric(r.Trim), names[i])
		printTail(report, r, tailMS)
	}
	fmt.Fprintln(report, "Delay in samples · Δ vs previous factor (dB) · trim suggestion (dB), not applied")
	if err := report.Flush(); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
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
