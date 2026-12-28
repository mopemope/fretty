package main

import (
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
	opts, err := parseTransfer("show", command, args)
	if err != nil {
		fmt.Fprintln(stderr, err)
		printCommandHelp([]string{"help", "show", command}, stderr)
		return 2
	}
	cfg, err := libraryConfig(opts.config, opts.dir)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	c, err := library.ScanEditor(cfg)
	if err == nil {
		if command == "backup" {
			err = c.BackupShow(opts.file, opts.part == "slots")
		} else {
			err = c.RestoreShow(opts.file, opts.apply, w)
		}
	}
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	if !opts.check {
		fmt.Fprintf(w, "Show %s complete %q\n", command, opts.file)
	}
	return 0
}
