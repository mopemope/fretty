package main

import (
	"encoding/json/v2"
	"fmt"
	"io"
	"slices"

	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/toneplan"
)

func runProfile(args []string, out, stderr io.Writer) int {
	switch {
	case slices.Equal(args, []string{"clear", "--yes"}):
		if err := library.ClearToneProfile(); err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintln(out, "Personal tone profile cleared.")
		return 0
	case slices.Equal(args, []string{"undo"}):
		p, err := library.UndoToneVote()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		fmt.Fprintf(out, "Last choice removed. %d remaining.\n", p.Count)
		return 0
	case slices.Equal(args, []string{"show"}), slices.Equal(args, []string{"show", "--json"}):
		r := toneplan.ProfileResult([]byte("{}"))
		if len(args) == 2 {
			if json.MarshalWrite(out, r) != nil || r.Code != "ok" {
				return 1
			}
			return 0
		}
		if r.Profile == nil {
			fmt.Fprintln(stderr, "Cannot read personal tone profile.")
			return 1
		}
		p := r.Profile
		fmt.Fprintf(out, "Personal Tone Profile · %d blind choices\n", p.Count)
		fmt.Fprintln(out, "        Lower  Higher  Trend")
		for i, v := range []library.Preference{p.Low, p.Middle, p.High, p.Crest} {
			fmt.Fprintf(out, "%-6s  %5d  %6d  %s\n", []string{"Low", "Mid", "High", "Crest"}[i], v.Lower, v.Higher, v.Trend)
		}
		for _, hint := range r.Hints {
			fmt.Fprintln(out, hint)
		}
		return 0
	default:
		fmt.Fprintln(stderr, "Use fretty profile show [--json], undo or clear --yes.")
		return 2
	}
}
