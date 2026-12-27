package main

import (
	"context"
	"encoding/json/v2"
	"io"
	"os"

	"github.com/charmbracelet/x/term"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/toneplan"
)

func runTone(args []string, in io.Reader, out io.Writer) int {
	r := tone(args, in)
	if json.MarshalWrite(out, r) != nil {
		return 1
	}
	if r.Code != "ok" {
		return 1
	}
	return 0
}
func tone(args []string, in io.Reader) toneplan.Result {
	bad := toneplan.Failure(toneplan.Invalid)
	if len(args) == 5 && args[0] == "import" {
		if in != os.Stdin || !term.IsTerminal(os.Stdin.Fd()) {
			return bad
		}
		cfg, err := config.LoadResolved("")
		if err != nil {
			return toneplan.Failure(toneplan.ConfigError)
		}
		return toneplan.Import(cfg, args[1], toneplan.Credit{Author: args[2], Source: args[3], License: args[4]})
	}
	var reference, dry string
	if len(args) >= 4 && args[0] == "match" && args[1] == "--json" && args[2] == "--reference" {
		if args[3] == "" {
			return bad
		}
		reference = args[3]
		if len(args) == 6 && args[4] == "--dry" && args[5] != "" {
			dry = args[5]
		} else if len(args) != 4 {
			return bad
		}
		args = args[:2]
	}
	stage := len(args) == 3 && args[0] == "evaluate" && args[2] == "--stage"
	if (len(args) != 2 && !stage) || args[1] != "--json" {
		return bad
	}
	data, err := io.ReadAll(io.LimitReader(in, toneplan.MaxJSON+1))
	if err != nil {
		return toneplan.InvalidRequest(args[0])
	}
	if reference != "" {
		ref, err := toneplan.LoadReference(reference, dry)
		if err != nil {
			return toneplan.Result{Version: 1, Code: "invalid_reference_audio", Hints: []string{err.Error()}}
		}
		return ref.Match(context.Background(), data)
	}
	switch args[0] {
	case "song_find", "song_load", "song_save", "song_delete":
		r, commit := toneplan.PrepareSong(context.Background(), args[0], data)
		if commit != nil {
			return commit()
		}
		return r
	}
	r := toneplan.Execute(context.Background(), args[0], data)
	if stage {
		r.Stage()
	}
	return r
}
