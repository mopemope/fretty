package tui

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/tuner"
)

// Leave room for the full gauge, both meters and preview controls.
func (p panel) largeTuner() bool {
	return p.tuning() && !p.compactTuner && !p.help && p.width >= 80 && p.height >= 22 && p.display.densityName() != "compact"
}

// Three cells per character, doubled horizontally to keep the notes legible
// on a tall terminal grid. Direction symbols have a wider canvas.
var tunerGlyphs = map[rune][5]string{
	'A': {" # ", "# #", "###", "# #", "# #"},
	'B': {"## ", "# #", "## ", "# #", "## "},
	'C': {"###", "#  ", "#  ", "#  ", "###"},
	'D': {"## ", "# #", "# #", "# #", "## "},
	'E': {"###", "#  ", "## ", "#  ", "###"},
	'F': {"###", "#  ", "## ", "#  ", "#  "},
	'G': {"###", "#  ", "# #", "# #", "###"},
	'#': {" # # ", "#####", " # # ", "#####", " # # "},
	'1': {" # ", "## ", " # ", " # ", "###"},
	'2': {"###", "  #", "###", "#  ", "###"},
	'3': {"###", "  #", " ##", "  #", "###"},
	'4': {"# #", "# #", "###", "  #", "  #"},
	'5': {"###", "#  ", "###", "  #", "###"},
	'6': {"###", "#  ", "###", "# #", "###"},
	'↑': {"  #  ", " ### ", "# # #", "  #  ", "  #  "},
	'↓': {"  #  ", "  #  ", "# # #", " ### ", "  #  "},
	'✓': {"     ", "    #", "   # ", "# #  ", " #   "},
	'?': {" ### ", "#   #", "  ## ", "     ", "  #  "},
	'·': {"   ", "   ", " # ", "   ", "   "},
	'–': {"", "", "──────", "", ""},
}

var tunerPixels = strings.NewReplacer("#", "██", " ", "  ")

func tunerColumn(title, symbol, color string, w int) []string {
	if symbol == "" {
		symbol = "–"
	}
	center := func(line string) string { return strings.Repeat(" ", max(0, (w-ansi.StringWidth(line))/2)) + line }
	lines := []string{center(title)}
	for row := range 5 {
		var cells []string
		for _, r := range symbol {
			glyph := tunerGlyphs[r][row]
			if r == '#' {
				// A narrow accidental keeps D#2 within a 23-cell column.
				glyph = strings.ReplaceAll(glyph, "#", "█")
			} else {
				glyph = tunerPixels.Replace(glyph)
			}
			cells = append(cells, glyph)
		}
		lines = append(lines, center(color+strings.Join(cells, " ")+"\x1b[0m"))
	}
	return lines
}

// Keep target, measured note and direction in fixed columns. Use the same
// filtered pitch and thresholds as the text; an unassigned pitch has no arrow.
func (p panel) tunerReadout(w, n int, measured string, pitch tuner.Pitch, stable bool) []string {
	target := ""
	if n != 0 {
		target = tuner.NoteName(tunings[p.tuningSet()].strings[n-1])
	} else if p.target == chromatic {
		target = measured
	}
	adjust, color := "–", "\x1b[1;33m"
	switch {
	case stable:
		adjust, color = "✓", "\x1b[1;32m"
	case pitch.Hz == 0:
		if measured != "" {
			adjust = "?"
		}
	default:
		adjust = tunerDirection(pitch.Cents)
		if adjust == "·" {
			color = "\x1b[1;36m"
		}
	}
	side := (w - 6) / 3
	middle := w - 6 - 2*side
	left := tunerColumn("TARGET", target, "\x1b[1;36m", side)
	input := tunerColumn("INPUT", measured, "\x1b[1m", middle)
	right := tunerColumn("ADJUST", adjust, color, side)
	return joinPanes(joinPanes(left, input, side, middle), right, side+middle+3, side)
}
