package tui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/library"
)

type detailField struct{ label, value string }

// Details are a snapshot of the selected catalog entry, independent of the
// draft stage. No file access or metadata lookup during rendering.
type entryDetails struct {
	fields     [5]detailField
	field, top int
	width      int
	rows       []string
}

func newEntryDetails(dir string, e library.Entry) *entryDetails {
	rel, err := filepath.Rel(dir, e.Path)
	if err != nil || !filepath.IsLocal(rel) {
		rel = ""
	}
	author := "作者"
	if e.Kind == "rig" {
		author = "各段の作者"
	}
	return &entryDetails{fields: [5]detailField{
		{"相対パス", rel}, {author, e.Author}, {"配布元", e.Source},
		{"利用条件", e.License}, {"SHA256", e.Hash},
	}}
}

// Input has already been quoted. Measure the whole grapheme even when it
// starts with ASCII (for example a digit followed by a keycap mark).
func detailPrefix(s string, width int) string {
	i := 0
	for i < len(s) {
		cluster, cells := ansi.FirstGraphemeCluster(s[i:], ansi.GraphemeWidth)
		if cells > width && i > 0 {
			break
		}
		width -= cells
		i += len(cluster)
	}
	return s[:i]
}

// Wrap once per field and width, not on every meter tick. Quote before
// wrapping so metadata cannot introduce terminal commands or extra rows.
func (d *entryDetails) layout(w, height int) int {
	if d.width != w || d.rows == nil {
		d.width = w
		value := d.fields[d.field].value
		switch {
		case strings.TrimSpace(value) == "":
			value = "不明"
		case d.field == 4 && len(value) == 64 && strings.Trim(value, "0123456789abcdefABCDEF") == "":
			if w < 64 {
				w = 32
			}
		default:
			value = strconv.Quote(value)
		}
		d.rows = nil
		for len(value) > 0 {
			line := detailPrefix(value, w)
			d.rows = append(d.rows, line)
			value = value[len(line):]
		}
	}
	n := min(height-5, 15)
	d.top = min(d.top, max(0, len(d.rows)-n))
	return n
}

func (d *entryDetails) move(key string, w, height int) {
	n := d.layout(w, height)
	last := max(0, len(d.rows)-n)
	field := d.field
	switch key {
	case "left":
		field = (field + len(d.fields) - 1) % len(d.fields)
	case "right":
		field = (field + 1) % len(d.fields)
	case "1", "2", "3", "4", "5":
		field = int(key[0] - '1')
	case "up":
		d.top = max(0, d.top-1)
	case "down":
		d.top = min(d.top+1, last)
	case "pgup":
		d.top = max(0, d.top-n)
	case "pgdown":
		d.top = min(d.top+n, last)
	case "home":
		d.top = 0
	case "end":
		d.top = last
	}
	if field != d.field {
		d.field, d.top, d.rows = field, 0, nil
	}
}

func (b *browser) detailLines(title string, w, height int) []string {
	d := b.details
	n := d.layout(w, height)
	e := b.entry()
	end := min(d.top+n, len(d.rows))
	lines := make([]string, n+5)
	lines[0] = title
	name := fmt.Sprintf("詳細 %d/%d %s %q", b.cursor+1, len(b.ids), e.Kind, e.Name)
	lines[1] = detailPrefix(name, w)
	if len(lines[1]) < len(name) {
		lines[1] = detailPrefix(lines[1], w-1) + "…"
	}
	lines[2] = fmt.Sprintf("%d/5 %s", d.field+1, d.fields[d.field].label)
	if len(d.rows) > n {
		lines[2] += fmt.Sprintf("  %d/%d 行", d.top+1, len(d.rows))
	}
	copy(lines[3:], d.rows[d.top:end])
	lines[n+3] = "1パス 2作者 3配布元 4条件 5SHA256"
	lines[n+4] = "←→項目 ↑↓行 PgUp/Dn  Esc 戻る"
	return lines
}
