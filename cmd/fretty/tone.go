package main

import (
	"encoding/json/v2"
	"errors"
	"io"
	"os"

	"github.com/charmbracelet/x/term"

	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/toneplan"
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
	cfg, err := config.LoadResolved("")
	if err != nil {
		return toneplan.Failure(errors.New("config_error"))
	}
	if len(args) == 5 && args[0] == "import" {
		if in != os.Stdin || !term.IsTerminal(os.Stdin.Fd()) {
			return bad
		}
		return toneplan.Import(cfg, args[1], toneplan.Credit{Author: args[2], Source: args[3], License: args[4]})
	}
	stage := len(args) == 3 && args[0] == "evaluate" && args[2] == "--stage"
	if (len(args) != 2 && !stage) || args[1] != "--json" {
		return bad
	}
	data, err := io.ReadAll(io.LimitReader(in, toneplan.MaxJSON+1))
	if err != nil {
		return bad
	}
	c, err := library.ScanConfig(cfg)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) || cfg.ModelDir == "" && cfg.IRDir == "" {
			return toneplan.Failure(toneplan.NoMatch)
		}
		return toneplan.Failure(errors.New("library_error"))
	}
	switch args[0] {
	case "search":
		var q toneplan.Query
		if toneplan.Decode(data, &q) == nil {
			return toneplan.SearchLocal(c, q, cfg.Audio)
		}
	case "evaluate":
		var req struct {
			Version int                 `json:"version"`
			Count   int                 `json:"count"`
			Code    string              `json:"code"`
			Plans   []toneplan.PlanSpec `json:"plans"`
		}
		if toneplan.Decode(data, &req) == nil && req.Version == 1 && req.Code == "ok" && req.Count == len(req.Plans) {
			return toneplan.Evaluate(c, req.Plans, stage)
		}
	case "plan":
		var req struct {
			Plans []toneplan.PlanSpec `json:"plans"`
		}
		if toneplan.Decode(data, &req) == nil {
			return toneplan.Plan(c, req.Plans)
		}
	}
	return bad
}
