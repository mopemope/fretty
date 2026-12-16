package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime/debug"
	"strings"

	"github.com/mopemope/fretty.go/internal/config"
)

const usage = `使い方:
  fretty help | --help
  fretty version
  fretty config validate --file PATH
  fretty tui --file PATH [--preset PATH] [--diagnostics PATH]     (Linux + cgo, 端末必須, 起動時ミュート)
  fretty nam --file PATH [--diagnostics PATH]     (Linux + cgo, model_file 必須, 起動時ミュート)
  fretty bypass --file PATH [--diagnostics PATH]  (Linux + cgo, 起動時ミュート)
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	switch {
	case len(args) == 0, len(args) == 1 && (args[0] == "help" || args[0] == "--help"):
		fmt.Fprint(stdout, usage)
	case len(args) == 1 && args[0] == "version":
		version := "devel"
		if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
			version = info.Main.Version
		}
		fmt.Fprintln(stdout, version)
	case len(args) >= 3 && (args[0] == "bypass" || args[0] == "nam" || args[0] == "tui") && args[1] == "--file" && args[2] != "":
		opts := args[3:]
		var preset, diagnostics string
		if args[0] == "tui" && len(opts) >= 2 && opts[0] == "--preset" && opts[1] != "" {
			preset, opts = opts[1], opts[2:]
		}
		if len(opts) == 2 && opts[0] == "--diagnostics" && opts[1] != "" {
			diagnostics = opts[1]
		} else if len(opts) != 0 {
			fmt.Fprint(stderr, usage)
			return 2
		}
		cfg, err := config.Load(args[2])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if args[0] == "bypass" && cfg.ModelFile != "" {
			fmt.Fprintln(stderr, "bypass では model_file を空にしてください")
			return 1
		}
		if preset != "" {
			if cfg.ModelFile != "" {
				fmt.Fprintln(stderr, "機材設定の model_file と --preset は併用できません")
				return 1
			}
			cfg.Preset, err = config.LoadPreset(preset)
			if err != nil {
				fmt.Fprintln(stderr, "preset:", err)
				return 1
			}
		} else if args[0] == "nam" || cfg.ModelFile != "" {
			if strings.TrimSpace(cfg.ModelFile) == "" {
				fmt.Fprintln(stderr, "nam には model_file が必要です")
				return 1
			}
			if !filepath.IsAbs(cfg.ModelFile) {
				cfg.ModelFile = filepath.Join(filepath.Dir(args[2]), cfg.ModelFile)
			}
		}
		if err := playback(cfg, stdout, args[0] == "tui", diagnostics); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
	case len(args) == 4 && args[0] == "config" && args[1] == "validate" && args[2] == "--file" && args[3] != "":
		if _, err := config.Load(args[3]); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(stdout, "設定の形式を確認。機材・モデルは未検証")
	default:
		fmt.Fprint(stderr, usage)
		return 2
	}
	return 0
}
