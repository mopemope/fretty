package tui

import (
	"fmt"
	"strconv"

	"github.com/mopemope/fretty.go/internal/library"
)

// Build from the active catalog, never from a possibly edited configuration file.
type libraryPaths struct {
	text, rows []string
	width, top int
}

func newLibraryPaths(c *library.Catalog) *libraryPaths {
	source, dirs, override := c.Paths()
	view := &libraryPaths{}
	add := func(key, value string) {
		label := "未設定"
		if value != "" {
			label = strconv.Quote(value)
		}
		view.text = append(view.text, key+" = "+label)
	}
	if source == "" {
		view.text = append(view.text, "設定ファイルなし")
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
		view.text = append(view.text, "  走査と保存はこの指定を優先")
	}
	return view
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
	n := min(max(1, height-3), len(v.rows))
	v.top = min(v.top, len(v.rows)-n)
	return n
}

func (v *libraryPaths) move(key string, w, height int) {
	n := v.layout(w, height)
	v.top = scrollTop(key, v.top, n, len(v.rows)-n)
}

func (v *libraryPaths) lines(title string, w, height int) []string {
	n := v.layout(w, height)
	heading := fmt.Sprintf("ライブラリ設定  %d–%d/%d", v.top+1, v.top+n, len(v.rows))
	lines := []string{title, heading}
	lines = append(lines, v.rows[v.top:v.top+n]...)
	return append(lines, "↑↓ 行  PgUp/Dn  F2 / Esc 戻る")
}
