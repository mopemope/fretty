package tui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/library"
)

func (b *browser) fileRows(rows int) []string {
	list := make([]string, rows)
	n := min(rows, len(b.ids))
	start := min(max(0, b.cursor-n/2), len(b.ids)-n)
	for j, id := range b.ids[start : start+n] {
		e := b.session.Entries[id]
		mark, fav := "  ", " "
		if start+j == b.cursor {
			mark = "› "
		}
		if e.Favorite {
			fav = "★"
		}
		name, extra := e.Name, e.Gear
		if e.Kind == "preset" || e.Kind == "rig" {
			name, extra = b.session.RelativePath(e.Path), e.Name
		}
		list[j] = fmt.Sprintf("%s%s %-6s %q  %q", mark, fav, e.Kind, name, extra)
	}
	return list
}

func joinPanes(left, right []string, lw, rw int) []string {
	for i, row := range left {
		row = ansi.Truncate(row, lw, "…")
		line := row + strings.Repeat(" ", max(0, lw-ansi.StringWidth(row))) + " │ "
		if i < len(right) {
			line += ansi.Truncate(right[i], rw, "…")
		}
		left[i] = line
	}
	return left
}

// Check the unfiltered scan snapshot, never the filesystem during redraw.
func (b *browser) referenceWarnings(e library.Entry) []string {
	var warnings []string
	for i, stage := range e.Stages {
		_, path := stagePaths(e.Path, stage.Path)
		id, ok := b.assets[path]
		var reason string
		switch {
		case path == "":
			reason = "未照合"
		case !ok || b.session.Entries[id].Kind != stage.Kind:
			reason = "一覧なし"
		case stage.SHA256 != "" && !strings.EqualFold(stage.SHA256, b.session.Entries[id].Hash):
			reason = "SHA256 不一致"
		default:
			continue
		}
		warnings = append(warnings, fmt.Sprintf("! %d段 %s %s", i+1, strings.ToUpper(stage.Kind), reason))
	}
	return warnings
}

func (b *browser) filePreview(e library.Entry, height int) []string {
	if e.Path == "" {
		return []string{"ファイル詳細", "選択なし"}
	}
	rows := []string{fmt.Sprintf("詳細  %s  %d/%d  %d B", strings.ToUpper(e.Kind), b.cursor+1, len(b.ids), e.Bytes)}
	add := func(label, value string) {
		if strings.TrimSpace(value) == "" {
			value = "不明"
		} else {
			value = strconv.Quote(detailPrefix(value, 68))
		}
		rows = append(rows, label+"  "+value)
	}
	warnings := b.referenceWarnings(e)
	if len(warnings) > 2 {
		warnings = []string{warnings[0], fmt.Sprintf("ほか %d 件の警告", len(warnings)-1)}
	}
	rows = append(rows, warnings...)
	add("名前", e.Name)
	add("相対パス", b.session.RelativePath(e.Path))
	add("作者", e.Author)
	add("配布元", e.Source)
	add("利用条件", e.License)
	if height-len(warnings) >= 10 && len(e.Hash) == 64 && strings.Trim(e.Hash, "0123456789abcdefABCDEF") == "" {
		rows = append(rows, "SHA256", e.Hash[:32], e.Hash[32:])
	} else {
		add("SHA256", e.Hash)
	}
	if e.Make != "" {
		add("メーカー", e.Make)
	}
	if e.Gear != "" {
		add("機材", e.Gear)
	}
	if len(e.Tags) > 0 {
		var tags strings.Builder
		for i, tag := range e.Tags {
			if i > 0 {
				tags.WriteString(", ")
			}
			tags.WriteString(detailPrefix(tag, 68))
			if tags.Len() >= 256 {
				break
			}
		}
		add("タグ", tags.String())
	}
	for i, stage := range e.Stages {
		if len(rows) >= height-1 {
			break
		}
		add(fmt.Sprintf("%d %s", i+1, strings.ToUpper(stage.Kind)), filepath.Base(stage.Path))
	}
	return append(rows[:min(len(rows), height-1)], "a  詳細を開く")
}
