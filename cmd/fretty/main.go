package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/mopemope/fretty/internal/audio"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/diagnostics"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/recording"
	"github.com/mopemope/fretty/internal/tonemcp"
	"github.com/mopemope/fretty/internal/toneplan"
	"github.com/mopemope/fretty/internal/tui"
)

const usage = `Usage:
  fretty help [COMMAND [SUBCOMMAND]] | -h | --help
  fretty version
  fretty doctor [--file PATH]
  fretty guitar set NAME [--pickup single|humbucker|p90] [--position neck|middle|bridge] [--output low|normal|high] [--tone bright|balanced|dark]
  fretty guitar list|off
  fretty guitar use NAME
  fretty guitar remove NAME --yes
  fretty profile show [--json]
  fretty profile undo
  fretty profile clear --yes
  fretty recording list [--limit N]
  fretty recording compare [--config PATH]  (terminal, offline until p or e)
  fretty recording select-di
  fretty recording clear-di
  fretty recording play --file PATH [--config PATH]  (Linux + cgo, terminal, starts muted)
  fretty diagnostics summary FILE [--nodes FILE] [--before-ms N]
  fretty diagnostics compare FILE FILE [FILE...]
  fretty config init
  fretty config setup  (choose or change audio devices, Linux + cgo, interactive terminal)
  fretty config validate [--file PATH]  (defaults to XDG fretty/config.toml)
  fretty config validate --playback [--file PATH]  (also check device names and input channel)
  fretty config paths [--file PATH]  (show config and resolved paths)
  fretty mcp --stdio [--allow-stage] [--allow-songs] [--allow-di] [--allow-profile] [--allow-guitar] [--reference WAV | --allow-reference]
  fretty tone target|recommend|guide|search|similar|match|plan|fx|refine|shape|history|compare|feedback --json  (read JSON from stdin)
  fretty tone song_find|song_load|song_save|song_delete --json
  fretty tone select-reference WAV
  fretty tone clear-reference
  fretty tone match --json --reference WAV [--dry WAV]  (read base or bases and optional start_ms, end_ms from stdin)
  fretty tone evaluate --json [--stage]
  fretty tone import FILE AUTHOR TONE3000_PAGE LICENSE
  fretty show backup [--config PATH] [--dir DIR] [--part show|slots] --out FILE
  fretty show restore [--config PATH] [--dir DIR] --file FILE (--check | --apply TOKEN)
  fretty show check [--file PATH] [--dir DIR] [--all] [--sound [--dry WAV] [--full-scale-dbu N]] [--transitions [--wrap] [--probe [--oversample 1|2|4|auto]]]
  fretty library list [--file PATH] [--dir DIR] [--filter TEXT]
  fretty rig check --file PATH [--full-scale-dbu N] [--sound]
  fretty rig render --dry WAV [--out NEW.wav] [--tail-ms N] [--bpm N] [--oversample 1|2|4] [--full-scale-dbu N] RIG
  fretty rig compare [--bpm N] [--dry WAV] [--tail-ms N] [--oversample 1|2|4|all] [--full-scale-dbu N] RIG [RIG...]
  fretty rig backup [--config PATH] [--rig RELATIVE_PATH] --out FILE
  fretty rig restore [--config PATH] --file FILE (--check | --out-dir NEW_DIR)
  fretty model check --file PATH.nam [--size default|smallest|full]
  fretty tui [--file PATH] --library [DIR]  (offline editor)
  fretty tui --demo     (interactive terminal, silent, no audio device)
  fretty tui [--file PATH] --ai  (Linux + cgo, open AI proposals muted)
  fretty tui [--file PATH] --model PATH [--block-frames N]  (Linux + cgo, starts muted)
  fretty tui [--file PATH] --reamp DI.wav RIG RIG RIG ... --tournament [--tail-ms N] [--bpm N]  (3–8 Rigs, blind LUFS matches, starts muted)
  fretty tui [--file PATH] --reamp DI.wav RIG --edit [--tail-ms N] [--bpm N]  (Amp editor, stereo loop, starts muted)
  fretty tui [--file PATH] --reamp DI.wav RIG [RIG [--match-loudness] [--blind]] [--tail-ms N] [--bpm N]  (stereo loop, starts muted)
  fretty tui [--file PATH] --riff --compare A.nam B.nam [--extended] [--match-rms]  (Linux + cgo, compare models, starts muted)
  fretty tui [--file PATH] --riff --compare-factors PATH.nam A B [--extended]  (two distinct factors from 1, 2, 4, RMS matched, starts muted)
  fretty tui [--file PATH] --preset PATH --riff   (Linux + cgo, play a riff, starts muted)
  fretty tui [--file PATH] [--preset PATH | --rig PATH [--full-scale-dbu N] [--library [DIR] [--midi DEVICE [--midi-pickup] [--midi-max-db DB]]]] [--oversample 2|4|auto] [--block-frames N] [--diagnostics PATH]     (Linux + cgo, terminal required, starts muted)
  fretty nam [--file PATH] [--oversample 1|2|4|auto] [--diagnostics PATH]     (Linux + cgo, requires model_file, tries 2x by default, starts muted)
  fretty bypass [--file PATH] [--diagnostics PATH]  (Linux + cgo, starts muted)
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	return runCLI(args, stdout, stderr, playback)
}

// Handle help before opening files, devices or interactive sessions.
// Keep the tone and MCP protocol entry points unchanged.
func printCommandHelp(args []string, out io.Writer) bool {
	if len(args) < 2 || args[0] == "tone" || args[0] == "mcp" {
		return false
	}
	explicit := args[0] == "help"
	// The transfer commands also accepted -help through Go's flag package.
	transfer := (args[0] == "rig" || args[0] == "show") && (args[1] == "backup" || args[1] == "restore")
	if explicit {
		args = args[1:]
	} else if i := slices.IndexFunc(args, func(arg string) bool {
		return arg == "-h" || arg == "--help" || transfer && arg == "-help"
	}); i > 0 {
		args = args[:i]
	} else {
		return false
	}
	topic := args[0]
	sub := ""
	switch topic {
	case "guitar", "profile", "recording", "diagnostics", "config", "library", "show", "rig", "model", "tone":
		if len(args) > 1 && !strings.HasPrefix(args[1], "-") {
			sub = args[1]
		}
	}
	if explicit && (len(args) > 2 || len(args) == 2 && sub == "") {
		return false
	}
	var lines []string
	for line := range strings.SplitSeq(usage, "\n") {
		fields := strings.Fields(line)
		if len(fields) < 2 || fields[1] != topic {
			continue
		}
		if sub != "" {
			if len(fields) < 3 || !slices.Contains(strings.Split(fields[2], "|"), sub) {
				continue
			}
			line = strings.Replace(line, fields[2], sub, 1)
		}
		lines = append(lines, line)
	}
	if len(lines) == 0 {
		return false
	}
	if topic == "tui" {
		fmt.Fprintln(out, "Try the silent demo with fretty tui --demo")
		var offline, input, compare []string
		for _, line := range lines {
			switch {
			case strings.Contains(line, "--demo"), strings.Contains(line, "offline editor"):
				offline = append(offline, line)
			case strings.Contains(line, "--riff"), strings.Contains(line, "--reamp"):
				compare = append(compare, line)
			default:
				input = append(input, line)
			}
		}
		lines = append([]string{"Silent demo and offline editor (no device)"}, offline...)
		lines = append(lines, "Live input (including --rig PATH --library)")
		lines = append(lines, input...)
		lines = append(lines, "Riff and reamp playback")
		lines = append(lines, compare...)
	}
	fmt.Fprintln(out, "Usage:")
	fmt.Fprintln(out, strings.Join(lines, "\n"))
	return true
}

func runCLI(args []string, stdout, stderr io.Writer, play func(config.Config, io.Writer, bool, string, *dsp.Mono) error) int {
	if printCommandHelp(args, stdout) {
		return 0
	}
	if len(args) > 0 && args[0] == "guitar" {
		return runGuitar(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "profile" {
		return runProfile(args[1:], stdout, stderr)
	}
	if len(args) > 0 && args[0] == "recording" {
		if len(args) > 1 && args[1] == "compare" {
			path := ""
			if len(args) == 4 && args[2] == "--config" && strings.TrimSpace(args[3]) != "" && !strings.HasPrefix(args[3], "--") {
				path = args[3]
			} else if len(args) != 2 {
				fmt.Fprintln(stderr, "fretty recording compare [--config PATH]")
				return 2
			}
			out, ok := stdout.(*os.File)
			if !ok || !term.IsTerminal(out.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
				fmt.Fprintln(stderr, "recording compare requires a terminal on stdin and stdout")
				return 1
			}
			cfg, err := optionalConfig(path)
			if err == nil {
				err = compareTakes(cfg, out)
			}
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			return 0
		}
		if len(args) == 2 && (args[1] == "select-di" || args[1] == "clear-di") {
			var err error
			if args[1] == "select-di" {
				err = chooseDI(stdout)
			} else {
				err = recording.ClearDI()
			}
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			return 0
		}
		if len(args) > 1 && args[1] == "list" {
			limit := 10
			if len(args) == 4 && args[2] == "--limit" {
				limit, _ = strconv.Atoi(args[3])
			} else if len(args) != 2 {
				limit = 0
			}
			if limit < 1 || limit > 100 {
				fmt.Fprintln(stderr, "fretty recording list [--limit N] (1–100)")
				return 2
			}
			takes, err := recording.Recent(limit)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			if len(takes) == 0 {
				fmt.Fprintln(stdout, "No matching recordings.")
			}
			for _, take := range takes {
				ms := int64(take.Frames) * 1000 / recording.Rate
				fmt.Fprintf(stdout, "%02d:%02d.%03d  %q\n", ms/60000, ms/1000%60, ms%1000, take.Path)
			}
			return 0
		}
		path := ""
		if len(args) == 6 && args[4] == "--config" && strings.TrimSpace(args[5]) != "" {
			path = args[5]
			args = args[:4]
		}
		if len(args) != 4 || args[1] != "play" || args[2] != "--file" || strings.TrimSpace(args[3]) == "" {
			fmt.Fprintln(stderr, "fretty recording list [--limit N]\nfretty recording compare [--config PATH]\nfretty recording select-di\nfretty recording clear-di\nfretty recording play --file PATH [--config PATH]")
			return 2
		}
		if err := playRecording(args[3], path, stdout); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "mcp" {
		var opts tonemcp.Options
		valid := len(args) >= 2 && args[1] == "--stdio"
		var reference string
		for i := 2; i < len(args); i++ {
			flag := args[i]
			switch {
			case flag == "--allow-reference" && !opts.SelectedReference && reference == "":
				opts.SelectedReference = true
			case flag == "--reference" && !opts.SelectedReference && reference == "" && i+1 < len(args) && args[i+1] != "" && !strings.HasPrefix(args[i+1], "--"):
				i++
				reference = args[i]
			case flag == "--allow-di" && !opts.DI:
				opts.DI = true
			case flag == "--allow-guitar" && !opts.Guitar:
				opts.Guitar = true
			case flag == "--allow-profile" && !opts.Profile:
				opts.Profile = true
			case flag == "--allow-songs" && !opts.Songs:
				opts.Songs = true
			case flag == "--allow-stage" && !opts.Stage:
				opts.Stage = true
			default:
				valid = false
			}
		}
		if !valid {
			fmt.Fprintln(stderr, "fretty mcp --stdio [--allow-stage] [--allow-songs] [--allow-di] [--allow-profile] [--allow-guitar] [--reference WAV | --allow-reference]")
			return 2
		}
		if reference != "" {
			ref, err := toneplan.LoadReference(reference, "")
			if err != nil {
				fmt.Fprintln(stderr, "mcp:", err)
				return 1
			}
			opts.Reference = ref
		}
		if err := tonemcp.ServeWithOptions(os.Stdin, stdout, opts); err != nil {
			// stdout carries only protocol messages. Hosts log stderr.
			fmt.Fprintln(stderr, "mcp:", err)
			return 1
		}
		return 0
	}
	if len(args) > 0 && args[0] == "tone" {
		if len(args) == 3 && args[1] == "select-reference" {
			if err := toneplan.SelectReference(args[2]); err != nil {
				fmt.Fprintln(stderr, "Cannot select reference. Check the local WAV and private data folder.")
				return 1
			}
			fmt.Fprintln(stdout, "Selected for 30 minutes. Revoke with fretty tone clear-reference.")
			return 0
		}
		if len(args) == 2 && args[1] == "clear-reference" {
			if err := toneplan.ClearReference(); err != nil {
				fmt.Fprintln(stderr, "Cannot clear the reference selection.")
				return 1
			}
			fmt.Fprintln(stdout, "Reference selection cleared.")
			return 0
		}
		return runTone(args[1:], os.Stdin, stdout)
	}
	if len(args) >= 2 && args[0] == "rig" && (args[1] == "backup" || args[1] == "restore") {
		return runRigReferences(args[1], args[2:], stdout, stderr)
	}
	switch {
	case len(args) == 0, len(args) == 1 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h"):
		fmt.Fprint(stdout, usage)
	case len(args) >= 3 && args[0] == "diagnostics" && args[1] == "summary":
		var nodes string
		before := diagnostics.DefaultBeforeMS
		opts := args[3:]
		if len(opts) >= 2 && opts[0] == "--nodes" && opts[1] != "" && !strings.HasPrefix(opts[1], "--") {
			nodes, opts = opts[1], opts[2:]
		}
		if len(opts) == 2 && opts[0] == "--before-ms" {
			before, _ = strconv.Atoi(opts[1])
			if !diagnostics.ValidBeforeMS(before) {
				fmt.Fprintln(stderr, "Set --before-ms from 1 to 60000")
				return 2
			}
		} else if len(opts) != 0 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		if err := diagnostics.SummaryWindow(stdout, args[2], nodes, before); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case len(args) >= 4 && args[0] == "diagnostics" && args[1] == "compare":
		if err := diagnostics.Compare(stdout, args[2:]); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case len(args) >= 2 && args[0] == "show" && (args[1] == "backup" || args[1] == "restore"):
		return showTransfer(args[1], args[2:], stdout, stderr)
	case len(args) >= 2 && args[0] == "show" && args[1] == "check":
		return runShowCheck(args[2:], stdout, stderr)
	case len(args) >= 2 && args[0] == "library" && args[1] == "list":
		opts := args[2:]
		var path, dir, query string
		if len(opts) >= 2 && opts[0] == "--file" && opts[1] != "" {
			path, opts = opts[1], opts[2:]
		}
		if len(opts) >= 2 && opts[0] == "--dir" && opts[1] != "" {
			dir, opts = opts[1], opts[2:]
		}
		if len(opts) == 2 && opts[0] == "--filter" {
			query = opts[1]
		} else if len(opts) != 0 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		cfg, err := libraryConfig(path, dir)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		catalog, err := library.ScanConfig(cfg)
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		for _, id := range catalog.Filter(query, false, false) {
			e := catalog.Entries[id]
			fmt.Fprintf(stdout, "%s  %d B  %q  %q  %q  %q  %q  %q\n", e.Kind, e.Bytes, e.Name, e.Author, e.Make, e.Gear, e.Tags, e.Path)
		}
		if catalog.Skipped != 0 {
			fmt.Fprintf(stderr, "Skipped %d entries\n", catalog.Skipped)
		}
	case (len(args) == 1 || len(args) == 3 && args[1] == "--file" && args[2] != "") && args[0] == "doctor":
		var file string
		if len(args) == 3 {
			file = args[2]
		}
		return doctor(file, stdout)
	case len(args) == 1 && args[0] == "version":
		version := "devel"
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			version = info.Main.Version
		}
		fmt.Fprintln(stdout, version)
		fmt.Fprintln(stdout, "NAM build:", dsp.NAMBuild)
	case len(args) == 2 && args[0] == "tui" && args[1] == "--demo":
		out, ok := stdout.(*os.File)
		if !ok || !term.IsTerminal(out.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
			fmt.Fprintln(stderr, "tui --demo requires a terminal on stdin and stdout")
			return 1
		}
		if err := tui.RunDemo(os.Stdin, out); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case args[0] == "bypass" || args[0] == "nam" || args[0] == "tui":
		opts := args[1:]
		validPath := func(v string) bool { return strings.TrimSpace(v) != "" && !strings.HasPrefix(v, "--") }
		var path string
		if len(opts) >= 2 && opts[0] == "--file" && validPath(opts[1]) {
			path, opts = opts[1], opts[2:]
		}
		// Never consume playback-only options as paths in a live-input command.
		isReampFlag := func(s string) bool {
			return s == "--reamp" || s == "--tournament" || s == "--tail-ms" || s == "--edit" || s == "--match-loudness" || s == "--blind"
		}
		if slices.ContainsFunc(opts, isReampFlag) && (args[0] != "tui" || opts[0] != "--reamp") {
			fmt.Fprint(stderr, usage)
			return 2
		}
		startAI := args[0] == "tui" && len(opts) == 1 && opts[0] == "--ai"
		if startAI {
			opts = nil
		} else if slices.Contains(opts, "--ai") {
			fmt.Fprint(stderr, usage)
			return 2
		}
		if args[0] == "tui" && len(opts) != 0 && opts[0] != "--model" && slices.Contains(opts, "--model") {
			fmt.Fprint(stderr, usage)
			return 2
		}
		if args[0] == "tui" && (len(opts) == 1 || len(opts) == 2 && validPath(opts[1])) && opts[0] == "--library" {
			load := config.LoadResolved
			if len(opts) == 2 {
				load = optionalConfig
			}
			cfg, err := load(path)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			if len(opts) == 2 {
				cfg.LibraryDir = opts[1]
			}
			out, ok := stdout.(*os.File)
			if !ok || !term.IsTerminal(out.Fd()) || !term.IsTerminal(os.Stdin.Fd()) {
				fmt.Fprintln(stderr, "Library editing requires an interactive terminal")
				return 1
			}
			if err := tui.RunLibrary(os.Stdin, out, cfg); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			return 0
		}
		var preset, rig, model, diagnostics string
		if args[0] == "tui" && len(opts) > 0 && opts[0] == "--model" {
			if !(len(opts) == 2 || len(opts) == 4 && opts[2] == "--block-frames") ||
				!validPath(opts[1]) {
				fmt.Fprint(stderr, usage)
				return 2
			}
			model, opts = opts[1], opts[2:]
		}
		var scale *float64
		if args[0] == "tui" && len(opts) >= 2 && opts[0] == "--rig" && validPath(opts[1]) {
			rig, opts = opts[1], opts[2:]
			if len(opts) >= 2 && opts[0] == "--full-scale-dbu" {
				var err error
				scale, err = fullScale(opts[1])
				if err != nil {
					fmt.Fprintln(stderr, err)
					return 2
				}
				opts = opts[2:]
			}
		}
		if rig == "" && args[0] == "tui" && len(opts) >= 2 && opts[0] == "--preset" && validPath(opts[1]) {
			preset, opts = opts[1], opts[2:]
		}
		var compare [2]string
		var factors [2]int
		var extended, matchRMS, matchLoudness, blind bool
		var di string
		var editDI bool
		var tournament []string
		var reampBPM, tailMS int
		if args[0] == "tui" && rig == "" && preset == "" && model == "" && len(opts) > 0 && opts[0] == "--reamp" {
			if len(opts) < 3 || !validPath(opts[1]) || !validPath(opts[2]) {
				fmt.Fprint(stderr, usage)
				return 2
			}
			di, compare[0], opts = opts[1], opts[2], opts[3:]
			if n := len(opts); n >= 2 && opts[n-2] == "--bpm" {
				bpm, err := parseBPM(opts[n-1])
				if err != nil {
					fmt.Fprintln(stderr, err)
					return 2
				}
				reampBPM, opts = bpm, opts[:n-2]
			}
			if n := len(opts); n >= 2 && opts[n-2] == "--tail-ms" {
				value, err := parseTailMS(opts[n-1])
				if err != nil {
					fmt.Fprintln(stderr, err)
					return 2
				}
				tailMS, opts = value, opts[:n-2]
			}
			if n := len(opts); n > 0 && opts[n-1] == "--tournament" {
				if n < 3 || n > config.MaxTournamentRigs {
					fmt.Fprintln(stderr, "Use 3–8 different Rigs for --tournament")
					return 2
				}
				tournament = []string{compare[0]}
				for _, path := range opts[:n-1] {
					if !validPath(path) || slices.Contains(tournament, path) {
						fmt.Fprintln(stderr, "Use 3–8 different Rigs for --tournament")
						return 2
					}
					tournament = append(tournament, path)
				}
				compare[1], blind, matchLoudness, opts = tournament[1], true, true, nil
			}
			if len(opts) == 1 && opts[0] == "--edit" {
				editDI = true
				rig, compare[0], opts = compare[0], "", nil
			}
			if len(opts) > 0 {
				if !validPath(opts[0]) {
					fmt.Fprintln(stderr, "Provide two Rigs for A/B options")
					return 2
				}
				compare[1], opts = opts[0], opts[1:]
			}
			for _, option := range opts {
				switch {
				case option == "--match-loudness" && !matchLoudness:
					matchLoudness = true
				case option == "--blind" && !blind:
					blind = true
				default:
					fmt.Fprint(stderr, usage)
					return 2
				}
			}
			opts = nil
		}
		// A comparison owns the entire remainder of the command line.
		if args[0] == "tui" && rig == "" && preset == "" && len(opts) >= 2 && opts[0] == "--riff" {
			switch {
			case opts[1] == "--compare" && len(opts) >= 4 && validPath(opts[2]) && validPath(opts[3]):
				compare, opts = [2]string{opts[2], opts[3]}, opts[4:]
			case opts[1] == "--compare-factors":
				const factorHelp = "--compare-factors PATH.nam A B requires two distinct factors from 1, 2, 4"
				if len(opts) < 5 || !validPath(opts[2]) {
					fmt.Fprintln(stderr, factorHelp)
					return 2
				}
				allowed := map[string]int{"1": 1, "2": 2, "4": 4}
				factors = [2]int{allowed[opts[3]], allowed[opts[4]]}
				if factors[0] == 0 || factors[1] == 0 || factors[0] == factors[1] {
					fmt.Fprintln(stderr, factorHelp)
					return 2
				}
				compare, opts = [2]string{opts[2], opts[2]}, opts[5:]
				matchRMS = true
			default:
				fmt.Fprint(stderr, usage)
				return 2
			}
			for _, opt := range opts {
				switch {
				case opt == "--extended" && !extended:
					extended = true
				case opt == "--match-rms" && factors[0] != 0:
					fmt.Fprintln(stderr, "--compare-factors matches RMS automatically. Remove --match-rms.")
					return 2
				case opt == "--match-rms" && !matchRMS:
					matchRMS = true
				default:
					fmt.Fprint(stderr, usage)
					return 2
				}
			}
		}
		riff := editDI || compare[0] != "" || preset != "" && len(opts) == 1 && opts[0] == "--riff"
		if riff {
			opts = nil
		}
		var dir string
		withLibrary := rig != "" && len(opts) > 0 && opts[0] == "--library"
		if withLibrary {
			opts = opts[1:]
			if len(opts) > 0 && validPath(opts[0]) {
				dir, opts = opts[0], opts[1:]
			}
		}
		var midi string
		var midiOutput config.MIDIOutput
		if withLibrary && len(opts) >= 2 && opts[0] == "--midi" {
			if !tui.ValidMIDIPath(opts[1]) {
				fmt.Fprintln(stderr, "Set --midi to an ALSA device such as /dev/snd/midiC0D0")
				return 2
			}
			midi, opts = opts[1], opts[2:]
			if len(opts) > 0 && opts[0] == "--midi-pickup" {
				midiOutput.Pickup, opts = true, opts[1:]
			}
			if len(opts) >= 2 && opts[0] == "--midi-max-db" {
				n, err := strconv.Atoi(opts[1])
				if err != nil || n < dsp.MinGainDB || n > dsp.MaxGainDB {
					fmt.Fprintf(stderr, "Set --midi-max-db from %d to %d dB\n", dsp.MinGainDB, dsp.MaxGainDB)
					return 2
				}
				midiOutput.MaxDB, opts = &n, opts[2:]
			}
		}
		var oversample string
		// Only the fixed NAM player defaults to a budgeted 2x request.
		// TUI editing relies on the original single-rate processor.
		if args[0] == "nam" {
			oversample = "2"
		}
		if args[0] != "bypass" && len(opts) >= 2 && opts[0] == "--oversample" {
			switch opts[1] {
			case "2", "4", "auto":
				oversample, opts = opts[1], opts[2:]
			case "1":
				if args[0] == "nam" {
					oversample, opts = "", opts[2:]
				}
			}
		}
		var frames int
		if args[0] == "tui" && len(opts) >= 2 && opts[0] == "--block-frames" {
			n, err := strconv.Atoi(opts[1])
			if err != nil || !config.ValidBlockFrames(n) {
				fmt.Fprintln(stderr, "Set --block-frames to 64, 128, 256 or 512")
				return 2
			}
			frames, opts = n, opts[2:]
		}
		if len(opts) == 2 && opts[0] == "--diagnostics" && validPath(opts[1]) {
			diagnostics = opts[1]
		} else if len(opts) != 0 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		cfg, err := config.LoadResolved(path)
		if err != nil {
			fmt.Fprintln(stderr, err)
			if errors.Is(err, config.ErrNoConfig) || path != "" && errors.Is(err, os.ErrNotExist) {
				fmt.Fprintln(stderr, "For first-time device configuration, run fretty config setup.")
			}
			return 1
		}
		if args[0] == "bypass" && cfg.ModelFile != "" {
			fmt.Fprintln(stderr, "Clear model_file for bypass")
			return 1
		}
		if compare[0] != "" {
			if cfg.ModelFile != "" {
				if di != "" {
					fmt.Fprintln(stderr, "Clear model_file before using --reamp")
				} else {
					fmt.Fprintln(stderr, "Clear model_file before using --compare")
				}
				return 1
			}
			cfg.Compare, cfg.CompareFactors = compare, factors
			if tournament != nil {
				copy(cfg.TournamentExtra[:], tournament[2:])
			}
			cfg.ReampBPM = reampBPM
			cfg.ReampDI, cfg.MatchLoudness, cfg.Blind = di, matchLoudness, blind
			cfg.ExtendedRiff, cfg.MatchRMS = extended, matchRMS
		} else if rig != "" {
			if cfg.ModelFile != "" {
				fmt.Fprintln(stderr, "Clear model_file before using --rig")
				return 1
			}
			cfg.Preset, err = cfg.LoadRig(rig)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			cfg.Rig.FullScale = scale
			warnRig(stderr, cfg.Preset)
		} else if preset != "" {
			if cfg.ModelFile != "" {
				fmt.Fprintln(stderr, "Clear model_file in the device config before using --preset")
				return 1
			}
			cfg.Preset, err = cfg.LoadPreset(preset)
			if err != nil {
				fmt.Fprintln(stderr, "preset:", err)
				return 1
			}
		} else if args[0] == "nam" || cfg.ModelFile != "" {
			if strings.TrimSpace(cfg.ModelFile) == "" {
				fmt.Fprintln(stderr, "Set model_file to use nam")
				return 1
			}
		}
		if frames != 0 {
			cfg.Audio.BlockFrames = frames
		}
		if oversample != "" && !cfg.HasEffects() {
			fmt.Fprintln(stderr, "--oversample requires a NAM or Rig")
			return 2
		}
		cfg.StartAI = startAI
		cfg.Oversample = oversample
		cfg.ConfiguredLibrary = withLibrary && dir == ""
		cfg.LibraryDir = dir
		cfg.MIDIDevice, cfg.MIDIOutput = midi, midiOutput
		cfg.Riff = riff
		cfg.ReampTailMS = tailMS
		if editDI {
			cfg.ReampDI, cfg.ReampBPM = di, reampBPM
		} else if riff {
			cfg.Name = "RIFF / " + cfg.Name
		}
		var prepared *dsp.Mono
		if model != "" {
			model, err = config.ExplicitModelPath(model)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			cfg.Preset.ModelFile = model
			prepared, err = audio.PrepareNAM(cfg.Preset, true)
			if err != nil {
				var pathErr *os.PathError
				if errors.As(err, &pathErr) {
					err = pathErr.Err
				}
				fmt.Fprintf(stderr, "Could not prepare --model %q: %v\n", model, err)
				fmt.Fprintln(stderr, "To try BYPASS, run fretty tui without --model and use a configuration with model_file unset or empty.")
				return 1
			}
		}
		if err := play(cfg, stdout, args[0] == "tui", diagnostics, prepared); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case len(args) >= 2 && args[0] == "rig" && (args[1] == "compare" || args[1] == "render"):
		return compareRigs(args[1], args[2:], stdout, stderr)
	case len(args) >= 4 && args[0] == "rig" && args[1] == "check" && args[2] == "--file" && args[3] != "":
		sound := len(args) > 4 && args[len(args)-1] == "--sound"
		if sound {
			args = args[:len(args)-1]
		}
		if len(args) != 4 && !(len(args) == 6 && args[4] == "--full-scale-dbu") {
			fmt.Fprint(stderr, usage)
			return 2
		}
		cfg, err := optionalConfig("")
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		p, err := cfg.LoadRig(args[3])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if len(args) == 6 {
			p.Rig.FullScale, err = fullScale(args[5])
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 2
			}
		}
		var m *dsp.Mono
		if sound {
			// Pin every asset so the probe, Cab inspection and fresh
			// comparison render all use the same bytes.
			ready, err := library.Prepare(p)
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			p, m = ready.Preset, ready.Mono
			m.ApplyAutoNAM(cfg.Audio.AutoNAMDBu)
			if err := checkSound(stdout, p, m); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
		} else {
			m, err = p.Rig.Prepare()
			if err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			m.SetGains(p.InputDB, p.OutputDB)
			m.SetMuted(false)
			if !m.ProbeRig() {
				fmt.Fprintln(stderr, "Non-finite Rig output. Check stage levels")
				return 1
			}
		}
		for i, b := range p.Rig.Blocks {
			if b.Branch != "" {
				fmt.Fprintf(stdout, "[%s] ", b.Branch)
			}
			c := m.Correction(i)
			fmt.Fprintf(stdout, "%q trim IN %+.2f / OUT %+.2f dB\n", b.ID, c.Input, c.Output)
		}
		warnRig(stderr, p)
		if p.Rig.Mixer != nil && p.Rig.Mixer.AutoAlign {
			l, r := m.Alignment()
			fmt.Fprintf(stdout, "Auto Align added delay L=%d R=%d samples\n", l, r)
		}
		if m.HasStereoIR() {
			if p.Rig.Blocks[len(p.Rig.Blocks)-1].Branch == "post" {
				fmt.Fprintln(stdout, "Shared post stage: stereo IR (L/R)")
			} else {
				fmt.Fprintln(stdout, "Final stage: stereo IR (L/R)")
			}
		}
		fmt.Fprintf(stdout, "Rig %q: %d blocks OK\n", p.Name, len(p.Rig.Blocks))
	case (len(args) == 4 || len(args) == 6 && args[4] == "--size") && args[0] == "model" && args[1] == "check" && args[2] == "--file" && args[3] != "":
		size := "default"
		if len(args) == 6 {
			size = strings.ToLower(args[5])
			if size == "lite" {
				size = "smallest"
			}
		}
		info, err := dsp.CheckSizedNAM(args[3], size)
		if err != nil {
			fmt.Fprintln(stderr, "NAM check failed:", err)
			return 1
		}
		fmt.Fprintf(stdout, "backend: %s\n", info.Backend)
		fmt.Fprintf(stdout, "size: %s / switch points: %v / gear: %q\n", info.Size, info.Sizes, info.GearType)
		name := "Unknown"
		if strings.TrimSpace(info.Name) != "" {
			name = strconv.Quote(info.Name)
		}
		fmt.Fprintf(stdout, "Name: %s\nFormat: %s (NAM %s)\nRate: %g Hz / mono\nLoaded and tested with finite output\n", name, info.Architecture, info.Version, info.SampleRate)
	case len(args) == 2 && args[0] == "config" && args[1] == "init":
		path, err := config.Init()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, path)
	case len(args) == 2 && args[0] == "config" && args[1] == "setup":
		return runSetup(os.Stdin, stdout, stderr)
	case (len(args) == 3 || len(args) == 5 && args[3] == "--file" && args[4] != "") && args[0] == "config" && args[1] == "validate" && args[2] == "--playback":
		var path string
		if len(args) == 5 {
			path = args[4]
		}
		cfg, err := config.LoadResolved(path)
		if err == nil {
			err = cfg.Audio.ValidatePlayback()
		}
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "Configuration format, device names and input channel range valid. Devices, formats, models and playback were not tested.")
	case (len(args) == 2 || len(args) == 4 && args[2] == "--file" && args[3] != "") && args[0] == "config" && (args[1] == "validate" || args[1] == "paths"):
		var path string
		if len(args) == 4 {
			path = args[3]
		}
		if args[1] == "paths" {
			if err := printConfigPaths(stdout, path); err != nil {
				fmt.Fprintln(stderr, err)
				return 1
			}
			return 0
		}
		if _, err := config.LoadResolved(path); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "Configuration format valid. Devices, models and playback were not tested.")
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	return 0
}

func runRigReferences(command string, args []string, stdout, stderr io.Writer) int {
	opts, err := parseTransfer("rig", command, args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		printCommandHelp([]string{"help", "rig", command}, stderr)
		return 2
	}
	cfg, err := config.LoadResolved(opts.config)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if command == "backup" {
		if err := library.BackupRigs(cfg, opts.rig, opts.file); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(stdout, "Saved Rig reference backup %q\n", opts.file)
		return 0
	}
	results, err := library.RestoreRigs(cfg.AssetDirs, opts.file, opts.outDir)
	for _, r := range results {
		fmt.Fprintf(stdout, "%s  %q stage %q  %q\n", r.Status, r.Rig, r.Stage, r.Path)
		if r.Status != "OK" && r.Source != "" {
			fmt.Fprintf(stdout, "  Obtain the asset manually from %s\n", r.Source)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if opts.outDir != "" {
		fmt.Fprintf(stdout, "Saved restored Rigs in %q\n", opts.outDir)
	}
	return 0
}

// Show the same bases used by the library without printing audio identifiers.
func printConfigPaths(out io.Writer, path string) error {
	cfg, err := config.LoadResolved(path)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "config = %q\n", cfg.SourcePath)
	printPath := func(key, value string) {
		if value == "" {
			fmt.Fprintf(out, "%s = (unset)\n", key)
		} else {
			fmt.Fprintf(out, "%s = %q\n", key, value)
		}
	}
	for _, dir := range cfg.LibraryDirectories() {
		printPath(dir.Key, dir.Path)
	}
	printPath("model_file", cfg.ModelFile)
	return nil
}

// Offline Rig commands also work without a device configuration.
func optionalConfig(path string) (config.Config, error) {
	cfg, err := config.LoadResolved(path)
	if errors.Is(err, config.ErrNoConfig) {
		return config.Config{}, nil
	}
	return cfg, err
}

func warnRig(w io.Writer, p config.Preset) {
	for _, pair := range p.DoubleCabPairs() {
		branch := pair.Branch
		if branch == "" {
			branch = "shared"
		}
		amp, cab := p.Rig.Blocks[pair.NAM-1], p.Rig.Blocks[pair.IR-1]
		hint := "Check for double cabinet filtering."
		if amp.Bypass || cab.Bypass || amp.Mix == 0 || cab.Mix == 0 {
			hint = "Pair inactive while bypassed or at zero Mix."
		}
		fmt.Fprintf(w, "Warning: %s stage %d amp_cab feeds stage %d cab IR. %s\n", branch, pair.NAM, pair.IR, hint)
	}
}

func fullScale(arg string) (*float64, error) {
	v, err := strconv.ParseFloat(arg, 64)
	if err != nil || !(v >= -40 && v <= 40) {
		return nil, fmt.Errorf("Set --full-scale-dbu between -40 and 40")
	}
	return &v, nil
}
