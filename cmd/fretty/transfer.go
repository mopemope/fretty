package main

import (
	"fmt"
	"strconv"
	"strings"
)

type transferOptions struct {
	config, dir, file, rig, part, apply, outDir string
	check                                       bool
}

// Never consume a switch such as --check as a missing destination or let
// a later flag replace a choice. Use --name=value for a leading dash.
func parseTransfer(kind, command string, args []string) (transferOptions, error) {
	var opts transferOptions
	fields := map[string]*string{"config": &opts.config}
	if kind == "show" {
		fields["dir"] = &opts.dir
	}
	if command == "backup" {
		fields["out"] = &opts.file
		if kind == "show" {
			fields["part"] = &opts.part
		} else {
			fields["rig"] = &opts.rig
		}
	} else {
		fields["file"] = &opts.file
		if kind == "show" {
			fields["apply"] = &opts.apply
		} else {
			fields["out-dir"] = &opts.outDir
		}
	}

	for len(args) > 0 {
		arg := args[0]
		args = args[1:]
		if arg == "--" && len(args) == 0 {
			break
		}
		option, ok := strings.CutPrefix(arg, "-")
		if !ok {
			return opts, fmt.Errorf("Unexpected argument %q", arg)
		}
		key, value, inline := strings.Cut(strings.TrimPrefix(option, "-"), "=")
		if key == "check" && command == "restore" {
			if opts.check {
				return opts, fmt.Errorf("Specify --check once")
			}
			if inline {
				if enabled, err := strconv.ParseBool(value); err != nil || !enabled {
					return opts, fmt.Errorf("Use --check to preview the restore")
				}
			}
			opts.check = true
			continue
		}
		dst, ok := fields[key]
		if !ok {
			return opts, fmt.Errorf("Unknown transfer option %q", arg)
		}
		if *dst != "" {
			return opts, fmt.Errorf("Specify --%s once", key)
		}
		if !inline && len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			value, args = args[0], args[1:]
		}
		if strings.TrimSpace(value) == "" {
			return opts, fmt.Errorf("Specify a value for --%s", key)
		}
		*dst = value
	}
	if opts.file == "" {
		return opts, fmt.Errorf("Specify a backup file")
	}
	if opts.part != "" && opts.part != "show" && opts.part != "slots" {
		return opts, fmt.Errorf("Choose --part show or --part slots")
	}
	if command == "restore" && opts.check == (opts.outDir != "" || opts.apply != "") {
		return opts, fmt.Errorf("Choose either a preview or a restore")
	}
	return opts, nil
}
