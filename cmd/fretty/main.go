package main

import (
	"fmt"
	"io"
	"os"
	"runtime/debug"

	"github.com/mopemope/fretty.go/internal/config"
)

const usage = `使い方:
  fretty help | --help
  fretty version
  fretty config validate --file PATH
  fretty bypass --file PATH  (Linux + cgo, 起動時ミュート)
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
	case len(args) == 3 && args[0] == "bypass" && args[1] == "--file" && args[2] != "":
		cfg, err := config.Load(args[2])
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		if cfg.ModelFile != "" {
			fmt.Fprintln(stderr, "bypass では model_file を空にしてください")
			return 1
		}
		if err := bypass(cfg.Audio, stdout); err != nil {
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
