package main

import (
	"context"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/mopemope/fretty/internal/audio"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

func showCheckOptions(args []string) map[string]string {
	opts := make(map[string]string)
	for len(args) > 0 {
		key := args[0]
		args = args[1:]
		if opts[key] != "" {
			return nil
		}
		switch key {
		case "--sound", "--all", "--transitions", "--wrap", "--probe":
			opts[key] = "yes"
		case "--dir", "--file", "--dry", "--full-scale-dbu", "--oversample":
			if len(args) == 0 || args[0] == "" || strings.HasPrefix(args[0], "--") {
				return nil
			}
			opts[key], args = args[0], args[1:]
		default:
			return nil
		}
	}
	if opts["--sound"] == "" && (opts["--dry"] != "" || opts["--full-scale-dbu"] != "") {
		return nil
	}
	if opts["--transitions"] == "" && (opts["--wrap"] != "" || opts["--probe"] != "") {
		return nil
	}
	switch opts["--oversample"] {
	case "":
	case "1", "2", "4", "auto":
		if opts["--probe"] == "" {
			return nil
		}
	default:
		return nil
	}
	return opts
}

func runShowCheck(args []string, w, stderr io.Writer) int {
	opts := showCheckOptions(args)
	if opts == nil {
		fmt.Fprint(stderr, usage)
		return 2
	}
	var scale *float64
	var err error
	if v := opts["--full-scale-dbu"]; v != "" {
		scale, err = fullScale(v)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 2
		}
	}
	cfg, err := libraryConfig(opts["--file"], opts["--dir"])
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	c, err := library.ScanEditor(cfg)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	all := opts["--all"] != ""
	report := c.CheckSavedShow(all)
	code := 0
	if report.ShowErr != nil {
		if !all {
			fmt.Fprintln(stderr, report.ShowErr)
		}
		code = 1
	} else if len(report.Songs) == 0 {
		fmt.Fprintln(stderr, "Setlist empty")
		code = 1
	}
	broken := false
	for _, song := range report.Songs {
		if song.Err != nil {
			broken = true
			code = 1
		}
	}
	if all {
		if !printReferences(w, "Show", report.ShowRefs, report.ShowErr, broken) {
			code = 1
		}
		if !printReferences(w, "Slot", report.SlotRefs, report.SlotsErr, false) {
			code = 1
		}
	}
	if opts["--transitions"] != "" && len(report.Songs) > 0 {
		if cfg.Audio.BlockFrames == 0 {
			cfg.Audio.BlockFrames = config.DefaultBlockFrames
			cfg.Audio.SampleRateHz = 48000
		}
		if !showTransitions(w, report.Songs, cfg.Audio, scale, opts) {
			code = 1
		}
	}
	if opts["--sound"] != "" && len(report.Songs) > 0 {
		dry, source, err := comparisonInput(opts["--dry"])
		if err == nil {
			fmt.Fprintf(w, "Offline · %s · %d frames at 48 kHz · 1x · no device room\n", source, len(dry))
			if !checkSongSound(w, report.Songs, dry, cfg.Audio.AutoNAMDBu, scale) {
				return 1
			}
			return code
		}
		fmt.Fprintf(stderr, "Sound check skipped: %v\n", err)
		code = 1
	}
	for i, song := range report.Songs {
		status := "OK"
		if song.Err != nil {
			status = song.Err.Error()
		}
		fmt.Fprintf(w, "%d %s %q\n", i+1, status, song.Name)
	}
	return code
}

func printReferences(w io.Writer, kind string, refs []library.ReferenceCheck, err error, failed bool) bool {
	if err != nil {
		fmt.Fprintf(w, "%s references: unreadable (%v)\n", kind, err)
		return false
	}
	for _, ref := range refs {
		if ref.Err != nil {
			fmt.Fprintf(w, "%s: %v\n", ref.Label, ref.Err)
			failed = true
		} else {
			fmt.Fprintf(w, "%s: OK\n", ref.Label)
		}
	}
	status := "OK"
	if failed {
		status = "FAILED"
	} else if kind == "Slot" && len(refs) == 0 {
		status = "none assigned"
	}
	fmt.Fprintf(w, "%s references: %s\n", kind, status)
	return !failed
}

// Repeated songs share only the result of a fresh render at the same tempo.
// Processors and audio buffers never survive into the next comparison.
func checkSongSound(w io.Writer, songs []library.SongCheck, dry []float32, device, scale *float64) bool {
	type soundKey struct {
		rig        library.RigRef
		scene, bpm int
	}
	seen := make(map[soundKey]int)
	rows := make([]toneplan.Comparison, len(songs))
	errs := make([]error, len(songs))
	for i, song := range songs {
		if song.Err != nil {
			errs[i] = song.Err
			continue
		}
		key := soundKey{song.Rig, song.Scene, song.BPM}
		if j, ok := seen[key]; ok {
			rows[i], errs[i] = rows[j], errs[j]
			continue
		}
		seen[key] = i
		p := song.Preset
		p.Rig.FullScale = scale
		group, err := toneplan.CompareRigAtTempo(p, dry, device, []int{1}, song.BPM)
		if err != nil {
			errs[i] = err
			continue
		}
		rows[i] = group[0]
	}
	toneplan.MatchLoudness(rows)
	ok := true
	for i, song := range songs {
		if errs[i] != nil {
			fmt.Fprintf(w, "%d ERROR %q · %v\n", i+1, song.Name, errs[i])
			ok = false
			continue
		}
		row := rows[i]
		status := "OK"
		switch {
		case row.Code == "silent":
			status = "SILENT"
		case row.Left.Clips+row.Right.Clips > 0:
			status = "CLIP"
		case row.TruePeak > 1:
			status = "PEAK"
		}
		if status != "OK" {
			ok = false
		}
		var delta, peak *float64
		if i > 0 && row.LUFS != nil && rows[i-1].LUFS != nil {
			delta = new(*row.LUFS - *rows[i-1].LUFS)
		}
		if row.TruePeak > 0 {
			peak = new(20 * math.Log10(row.TruePeak))
		}
		fmt.Fprintf(w, "%d %s %q · Rig %q", i+1, status, song.Name, song.Preset.Name)
		if song.Scene > 0 {
			fmt.Fprintf(w, " · Scene %c", 'A'+song.Scene-1)
		}
		fmt.Fprintf(w, " · %d BPM · %s LUFS · %s dBTP · clips %d/%d · Δ prev %s LU · trim %s dB\n",
			song.BPM, metric(row.LUFS), metric(peak), row.Left.Clips, row.Right.Clips, metric(delta), metric(row.Trim))
		warnRig(w, song.Preset)
	}
	fmt.Fprintln(w, "Clips L/R · suggested trim only · no changes applied")
	return ok
}

func showTransitions(w io.Writer, songs []library.SongCheck, a config.Audio, scale *float64, opts map[string]string) bool {
	mode := opts["--oversample"]
	if mode == "" {
		mode = "1"
	}
	fmt.Fprintf(w, "Transitions · offline · %d frames · requested %s · 20 ms fade is not switch latency\n", a.BlockFrames, mode)
	rows := audio.Rehearse(context.Background(), songs, a, scale, mode, opts["--wrap"] != "", opts["--probe"] != "")
	if len(rows) == 0 {
		fmt.Fprintln(w, "Need at least two songs")
		return true
	}
	ok := true
	for _, r := range rows {
		fmt.Fprintf(w, "%d -> %d  ", r.From+1, r.To+1)
		switch {
		case r.Err != nil:
			fmt.Fprintln(w, "Unavailable ·", r.Err)
			ok = false
		case r.Reason == "mute_scene":
			fmt.Fprintf(w, "Mute before scene · automatic NAM trim changes · %dx\n", r.Factor)
		case r.Reason == "mute_drive":
			fmt.Fprintf(w, "Mute before scene · Drive and gain change together · %dx\n", r.Factor)
		case r.Reason == "scene":
			fmt.Fprintf(w, "Scene in place · %dx · no reload\n", r.Factor)
		default:
			status := "Reload · fade candidate · budget not measured"
			switch r.Reason {
			case "delay_mismatch":
				status = "Muted restart · delay mismatch"
			case "factor_mismatch":
				status = "Muted restart · factor mismatch"
			case "over_budget":
				status = "Muted restart · over budget"
			case "admitted":
				status = "Reload · fade candidate · probe passed"
			case "unassessed":
				status = "Reload · budget unassessed"
			}
			fmt.Fprintf(w, "%s · %dx/%d -> %dx/%d (factor/delay samples) · prepare %s · warmup %d samples\n", status, r.Factor, r.Delay, r.NextFactor, r.NextDelay, r.Prepare.Round(1000), r.Warmup)
		}
		if r.SceneHint != "" {
			fmt.Fprintln(w, "  ", r.SceneHint)
		}
		if r.FromLoad != "" || r.ToLoad != "" {
			fmt.Fprintf(w, "  Steady · %s -> %s\n", steadyLabel(r.Factor, r.FromLoad), steadyLabel(r.NextFactor, r.ToLoad))
		}
	}
	fmt.Fprintln(w, "Live checks still apply: recording, unsaved edits, bypass and rhythm. If a fade is unavailable during rhythm, the current Rig stays active. Restart time unknown.")
	return ok
}

func steadyLabel(factor int, load string) string {
	if load == "" {
		return "unavailable"
	}
	return fmt.Sprintf("%dx %s", factor, load)
}
