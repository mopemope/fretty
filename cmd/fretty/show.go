package main

import (
	"flag"
	"fmt"
	"io"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/library"
)

func libraryConfig(path, dir string) (config.Config, error) {
	var cfg config.Config
	var err error
	if path != "" || dir == "" {
		cfg, err = config.LoadResolved(path)
	}
	cfg.LibraryDir = dir
	return cfg, err
}

func showTransfer(command string, args []string, w, stderr io.Writer) int {
	flags := flag.NewFlagSet("show "+command, flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("config", "", "Config path")
	dir := flags.String("dir", "", "Library override")
	var file, part, apply string
	var check bool
	if command == "backup" {
		flags.StringVar(&file, "out", "", "New backup file")
		flags.StringVar(&part, "part", "show", "show or slots")
	} else {
		flags.StringVar(&file, "file", "", "Backup file")
		flags.BoolVar(&check, "check", false, "Preview replacement")
		flags.StringVar(&apply, "apply", "", "Token from --check")
	}
	if flags.Parse(args) != nil || flags.NArg() != 0 || file == "" || command == "backup" && part != "slots" && part != "show" || command == "restore" && check == (apply != "") {
		flags.Usage()
		return 2
	}
	cfg, err := libraryConfig(*path, *dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	c, err := library.ScanEditor(cfg)
	if err == nil {
		if command == "backup" {
			err = c.BackupShow(file, part == "slots")
		} else {
			err = c.RestoreShow(file, apply, w)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !check {
		fmt.Fprintf(w, "Show %s complete %q\n", command, file)
	}
	return 0
}
