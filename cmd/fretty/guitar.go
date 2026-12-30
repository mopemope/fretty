package main

import (
	"fmt"
	"io"

	"github.com/mopemope/fretty/internal/toneplan"
)

func runGuitar(args []string, out, stderr io.Writer) int {
	usage := func() int {
		fmt.Fprintln(stderr, "Use fretty help guitar for names and options. Use a short model name without paths.")
		return 2
	}
	var g toneplan.Guitar
	switch {
	case len(args) == 1 && args[0] == "list":
		guitars, active, err := toneplan.ListGuitars()
		if err != nil {
			fmt.Fprintln(stderr, err)
			return 1
		}
		for _, v := range guitars {
			marker := " "
			if v.Name == active {
				marker = "*"
			}
			fmt.Fprintf(out, "%s %s  pickup=%s position=%s output=%s tone=%s\n", marker, v.Name, v.Pickup, v.Position, v.Output, v.Tone)
		}
		if active == "" {
			fmt.Fprintln(out, "No guitar selected.")
		}
		return 0
	case len(args) >= 2 && args[0] == "set" && len(args)%2 == 0:
		g.Name = args[1]
		fields := map[string]*string{"--pickup": &g.Pickup, "--position": &g.Position, "--output": &g.Output, "--tone": &g.Tone}
		for i := 2; i < len(args); i += 2 {
			dst := fields[args[i]]
			if dst == nil || *dst != "" || args[i+1] == "" {
				return usage()
			}
			*dst = args[i+1]
		}
		if !g.Valid() {
			return usage()
		}
	case len(args) == 2 && args[0] == "use", len(args) == 3 && args[0] == "remove" && args[2] == "--yes":
		g.Name = args[1]
	case len(args) == 1 && args[0] == "off":
	default:
		return usage()
	}
	if err := toneplan.ChangeGuitar(args[0], g); err != nil {
		fmt.Fprintln(stderr, err)
		return 1
	}
	switch args[0] {
	case "off":
		fmt.Fprintln(out, "No guitar selected.")
	case "remove":
		fmt.Fprintln(out, "Guitar removed.")
	default:
		fmt.Fprintln(out, "Selected guitar:", g.Name)
	}
	return 0
}
