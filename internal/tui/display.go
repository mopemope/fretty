package tui

import (
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
)

var themes = []string{"default", "contrast", "mono"}
var densities = []string{"auto", "compact", "roomy"}

type displayOptions struct{ theme, density int }

func displayDefaults() displayOptions {
	d := displayOptions{
		theme:   max(0, slices.Index(themes, os.Getenv("FRETTY_THEME"))),
		density: max(0, slices.Index(densities, os.Getenv("FRETTY_DENSITY"))),
	}
	if os.Getenv("NO_COLOR") != "" {
		d.theme = 2
	}
	return d
}

func (d displayOptions) themeName() string   { return themes[d.theme] }
func (d displayOptions) densityName() string { return densities[d.density] }

func (p panel) View() tea.View {
	v := p.renderView()
	switch p.display.themeName() {
	case "mono":
		v.SetContent(ansi.Strip(v.Content))
	case "contrast":
		rows := strings.Split(ansi.Strip(v.Content), "\n")
		for i, line := range rows {
			rows[i] = "\x1b[1;97;40m" + line + "\x1b[0m"
		}
		v.SetContent(strings.Join(rows, "\n"))
	}
	return v
}
