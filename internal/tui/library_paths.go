package tui

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/mopemope/fretty.go/internal/library"
)

// Build from the active catalog, never from a possibly edited configuration file.
type libraryPaths struct {
	proposal          *proposalView
	key, heading      string
	fixed, text, rows []string
	width, top        int
}

func newLibraryPaths(c *library.Catalog) *libraryPaths {
	source, dirs, override := c.Paths()
	view := &libraryPaths{key: "f2", heading: "Library paths"}
	add := func(key, value string) {
		label := "Unset"
		if value != "" {
			label = strconv.Quote(value)
		}
		view.text = append(view.text, key+" = "+label)
	}
	if source == "" {
		view.text = append(view.text, "No config file")
	} else {
		add("config", source)
	}
	for _, dir := range dirs {
		add(dir.Key, dir.Value)
		if dir.Value != dir.Path {
			view.text = append(view.text, "  → "+strconv.Quote(dir.Path))
		}
	}
	if override != "" {
		add("--library", override)
		view.text = append(view.text, "  Scan and save here first")
	}
	return view
}

func (b *browser) exclusions() *libraryPaths {
	v := &libraryPaths{key: "f3", heading: "Skipped and failed files"}
	add := func(path, reason string) {
		v.text = append(v.text, fmt.Sprintf("%d. %q", len(v.text)/2+1, reason), strconv.Quote(path))
	}
	for _, e := range b.session.Entries {
		if err, ok := b.loadFailures[e.Path]; ok {
			add(e.Path, err)
		}
	}
	for _, e := range b.session.Exclusions {
		add(e.Path, e.Reason)
	}
	if len(v.text) == 0 {
		v.text = []string{"No skipped or failed files"}
	}
	return v
}

func (v *libraryPaths) layout(w, height int) int {
	if v.width != w || v.rows == nil {
		v.width = w
		v.rows = nil
		for _, text := range v.text {
			for len(text) > 0 {
				line := detailPrefix(text, w)
				v.rows = append(v.rows, line)
				text = text[len(line):]
			}
		}
	}
	n := min(max(1, height-3-len(v.fixed)), len(v.rows))
	v.top = min(v.top, len(v.rows)-n)
	return n
}

func (v *libraryPaths) move(key string, w, height int) {
	n := v.layout(w, height)
	v.top = scrollTop(key, v.top, n, len(v.rows)-n)
}

func (v *libraryPaths) lines(title string, w, height int) []string {
	n := v.layout(w, height)
	heading := fmt.Sprintf("%s  %d–%d/%d", v.heading, v.top+1, v.top+n, len(v.rows))
	lines := []string{title, heading}
	lines = append(lines, v.fixed...)
	lines = append(lines, v.rows[v.top:v.top+n]...)
	return append(lines, "↑↓ Scroll PgUp/Dn  "+strings.ToUpper(v.key)+" / Esc Back")
}
