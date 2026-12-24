package tui

import (
	"os"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
)

var themes = []string{"default", "contrast", "mono"}
var densities = []string{"auto", "compact", "roomy"}

type displayOptions struct {
	theme, density                                   int
	simple, hideKeys, hideChanges, persist, readOnly bool
	keys                                             string
}

func displayDefaults() displayOptions {
	d := displayOptions{persist: true}
	v := displayPreferences{Theme: "default", Density: "auto", Keys: remappable}
	if err := library.DisplaySettings.Load(&v); err != nil || !validKeys(v.Keys) || !slices.Contains(themes, v.Theme) || !slices.Contains(densities, v.Density) {
		d.readOnly = true
	} else {
		d.theme = slices.Index(themes, v.Theme)
		d.density = slices.Index(densities, v.Density)
		d.simple, d.hideKeys, d.hideChanges, d.keys = v.SimpleMeters, v.HideShortcuts, v.HideChanges, v.Keys
	}
	if i := slices.Index(themes, os.Getenv("FRETTY_THEME")); i >= 0 {
		d.theme = i
	}
	if i := slices.Index(densities, os.Getenv("FRETTY_DENSITY")); i >= 0 {
		d.density = i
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
