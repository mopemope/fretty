package tui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
)

// Scan orders Entries by absolute path. Keep that rank for ambiguous files
// across roots, but only display components of the relative path.
func assetLabels(c *library.Catalog) map[string]string {
	type key struct{ kind, name, gear string }
	groups := make(map[key][]int)
	for id, e := range c.Entries {
		if e.Kind == "nam" || e.Kind == "ir" {
			k := key{e.Kind, e.Name, e.Gear}
			groups[k] = append(groups[k], id)
		}
	}
	short := func(text string) string {
		q := strconv.Quote(text)
		return ansi.Truncate(q[1:len(q)-1], 12, "…")
	}
	labels := make(map[string]string)
	for _, ids := range groups {
		if len(ids) < 2 {
			continue
		}
		parents := make(map[string]int)
		for _, id := range ids {
			path := c.Entries[id].Path
			if dir := filepath.Dir(c.RelativePath(path)); dir != "." {
				parent := short(filepath.Base(dir))
				labels[path] = parent
				parents[parent]++
			}
		}
		count := make(map[string]int)
		for _, id := range ids {
			path := c.Entries[id].Path
			if parents[labels[path]] != 1 {
				labels[path] = short(filepath.Base(path))
			}
			count[labels[path]]++
		}
		for _, id := range ids {
			path := c.Entries[id].Path
			label := labels[path]
			// Reserve # for ranks, including when a directory looks like a rank.
			if count[label] > 1 || strings.HasPrefix(label, "#") {
				label = "#" + strconv.Itoa(id+1)
			}
			labels[path] = "[" + label + "] "
		}
	}
	return labels
}

func rateHint(e library.Entry) string {
	if e.Kind != "nam" && e.Kind != "ir" {
		return ""
	}
	switch e.SampleRate {
	case 0:
		return "Rate unknown · need 48000 Hz"
	case 48000:
		return "Rate 48000 Hz"
	default:
		return fmt.Sprintf("%g Hz · need 48000 Hz", e.SampleRate)
	}
}

func rateBadge(e library.Entry) string {
	if e.Kind != "nam" && e.Kind != "ir" {
		return ""
	}
	switch e.SampleRate {
	case 48000:
		return "48k "
	case 0:
		return "Rate? "
	default:
		return fmt.Sprintf("%gk≠48k ", e.SampleRate/1000)
	}
}

func (b *browser) fileRows(rows, width int) []string {
	return b.list.lines(b.cursor, width, rows, func(id, width int) string {
		e := b.session.Entries[id]
		fav := " "
		if e.Favorite {
			fav = "★"
		}
		name, extra := e.Name, e.Gear
		if e.Kind == "preset" || e.Kind == "rig" {
			name, extra = b.session.RelativePath(e.Path), e.Name
		}
		prefix := fmt.Sprintf("%s %-6s %s", fav, e.Kind, b.labels[e.Path])
		prefix += rateBadge(e)
		body := fmt.Sprintf("%q  %q", name, extra)
		if e.Kind == "nam" && strings.TrimSpace(e.Model) != "" {
			space := width - ansi.StringWidth(prefix)
			if space >= 24 {
				model := ansi.Truncate(strconv.Quote(e.Model), space/2, "…")
				body = ansi.Truncate(body, space-2-ansi.StringWidth(model), "…") + "  " + model
			}
		}
		return prefix + body
	})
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
			reason = "Unchecked"
		case !ok || b.session.Entries[id].Kind != stage.Kind:
			reason = "Missing"
		case stage.SHA256 != "" && !strings.EqualFold(stage.SHA256, b.session.Entries[id].Hash):
			reason = "SHA256 mismatch"
		default:
			continue
		}
		warnings = append(warnings, fmt.Sprintf("! Stage %d %s %s", i+1, strings.ToUpper(stage.Kind), reason))
	}
	return warnings
}

func (b *browser) filePreview(e library.Entry, height int) []string {
	if e.Path == "" {
		return []string{"File details", "No selection"}
	}
	rows := []string{fmt.Sprintf("Selected %s %d/%d %d B", strings.ToUpper(e.Kind), b.cursor+1, len(b.ids), e.Bytes)}
	add := func(label, value string) {
		if strings.TrimSpace(value) == "" {
			value = "Unknown"
		} else {
			value = strconv.Quote(detailPrefix(value, 68))
		}
		rows = append(rows, label+"  "+value)
	}
	warnings := b.referenceWarnings(e)
	if len(warnings) > 1 {
		warnings = []string{warnings[0], fmt.Sprintf("%d more  a Details", len(warnings)-1)}
	}
	rows = append(rows, warnings...)
	if e.Kind == "nam" || e.Kind == "ir" {
		rows[0] += " · " + assetRole(e)
		rows[0] += " · " + rateHint(e)
	}
	if blocks := b.draft.Preset.Rig.Blocks; len(blocks) > 0 && height >= 12 && (e.Kind == "nam" || e.Kind == "ir") {
		current := blocks[b.draft.Index]
		if sameStageFile(b.draft.Preset.RigPath, current.File, current.SHA256, e) {
			rows = append(rows, "Same file as draft stage")
		} else {
			rows = append(rows, fmt.Sprintf("Draft %d · %s", b.draft.Index+1, cleanLabel(filepath.Base(current.File))))
		}
	}
	add("Name", e.Name)
	add("Relative path", b.session.RelativePath(e.Path))
	add("Author", e.Author)
	add("Source", e.Source)
	add("Terms", e.License)
	if height-len(warnings) >= 10 && len(e.Hash) == 64 && strings.Trim(e.Hash, "0123456789abcdefABCDEF") == "" {
		rows = append(rows, "SHA256", e.Hash[:32], e.Hash[32:])
	} else {
		add("SHA256", e.Hash)
	}
	if e.Make != "" {
		add("Make", e.Make)
	}
	if e.Kind == "nam" && e.Model != "" {
		add("Model", e.Model)
	}
	if e.Gear != "" {
		add("Gear", e.Gear)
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
		add("Tags", tags.String())
	}
	for i, stage := range e.Stages {
		if len(rows) >= height-1 {
			break
		}
		add(fmt.Sprintf("%d %s", i+1, strings.ToUpper(stage.Kind)), filepath.Base(stage.Path))
	}
	return append(rows[:min(len(rows), height-1)], "a Open details")
}

// Keep the draft in block order, independent of the selected catalog entry.
func (b *browser) rigRows(compact bool) []string {
	q := b.draft.Preset
	blocks := q.Rig.Blocks
	first, end := 0, len(blocks)
	if compact {
		first = max(0, b.draft.Index-1)
		end = min(end, b.draft.Index+2)
	}
	title := "←→ Draft Rig"
	if b.unsaved() {
		title = "←→ Unsaved draft"
	}
	if first > 0 {
		title += fmt.Sprintf("…↑%d", first)
	}
	if end < len(blocks) {
		title += fmt.Sprintf("…↓%d", len(blocks)-end)
	}
	if pitch := q.Rig.Pitch; pitch.Semitones != 0 || pitch.Mix != 0 {
		title += fmt.Sprintf(" %+dst %g", pitch.Semitones, pitch.Mix)
	}
	if q.Rig.FineTrimDB != 0 {
		title += fmt.Sprintf(" Fine %+.1f dB", q.Rig.FineTrimDB)
	}
	rows := []string{title + " " + strconv.Quote(q.Name)}
	if len(blocks) == 0 {
		if b.newRig() {
			return []string{"Empty Rig · Advanced editor", "1 Full Rig  2 Head + Cab  3 Dual Cab"}
		}
		return append(rows, "Empty")
	}
	for i := first; i < end; i++ {
		x := blocks[i]
		mark, state, role := " ", "ON", x.Role
		if i == b.draft.Index {
			mark = "›"
		}
		if x.Bypass {
			state = "BYP"
		}
		if role == "" || role == "unknown" {
			role = "Unknown"
		}
		if len(blocks) == 1 && role == "amp_head" {
			role = "Head"
			state += " · Cab IR missing"
			if !x.Bypass {
				state = "Cab IR missing"
			}
		}
		name := filepath.Base(x.File)
		if x.File == "" {
			name = x.ID
		}
		rows = append(rows, fmt.Sprintf("%s %d/%d %s %s %s %s %q", mark, i+1, len(blocks), branchLabel(x.Branch), strings.ToUpper(x.Kind), role, state, name))
	}
	return rows
}

const candidateHeading = "↑↓ Selected"

// Keep each key with its label. The selected stage can differ from the
// candidate in the file list, and only a complete split opens the mixer.
func (b *browser) stageKeys(width int) string {
	blocks := b.draft.Preset.Rig.Blocks
	if len(blocks) == 0 {
		return ""
	}
	stage := blocks[b.draft.Index]
	mix := ""
	if b.canOpenMixer() {
		mix = " c Mix"
	}
	keys := "z Role"
	if stage.Kind == "nam" {
		size := stage.Size
		if size == "" {
			size = "default"
		}
		detail := strings.TrimSpace(size + " " + stage.Role)
		keys = "n Role z Size"
		for _, label := range []string{"n Role z Size " + detail, "n Role z " + detail, "n Role z Size " + size} {
			if ansi.StringWidth(label+mix) <= width {
				keys = label
				break
			}
		}
	}
	keys += mix
	if ansi.StringWidth(keys) > width {
		return ""
	}
	if ansi.StringWidth(keys+" w Branch") <= width {
		keys += " w Branch"
	}
	return keys
}

func (b *browser) listLines(title, selection, status, warning string, controls []string, width, height, w int, muted bool) []string {
	e := b.entry()
	header := []string{title, b.tabBar(width)}
	rows := b.listRows(width, height)
	left := []string{candidateHeading}
	if len(b.ids) > 0 {
		if ansi.StringWidth(left[0]+" "+selection) > w && b.labels[e.Path] != "" {
			left[0] = "Selected"
		}
		left[0] += " " + selection
	}
	if rows > 0 {
		files := b.fileRows(rows, w)
		if len(b.ids) == 0 {
			files[0] = selection
		}
		left = append(left, files...)
	} else if len(b.ids) == 0 {
		left = append(left, selection)
	}

	split := width != w
	bodyHeight := height - len(header)
	var right []string
	if split && bodyHeight >= max(10, 1+len(b.draft.Preset.Rig.Blocks)+4) {
		right = b.rigRows(false)
	}

	// Reserve the route, warnings and primary keys before adding neighbors
	// around the selected draft stage. The page step uses the same listRows.
	route := "Playing " + strconv.Quote(b.original.Name)
	switch {
	case b.session.Offline:
		route = "Offline"
	case b.session.Return != nil && !b.switching && b.session.Next == nil:
		route = "Preview · y Keep / n Revert"
	case b.switching || b.session.Next != nil:
		route = "Switching"
		if muted {
			route += " Muted"
		}
	case muted:
		route = "Muted"
		if bodyHeight >= 12 {
			route += " · Playing " + strconv.Quote(b.original.Name)
		}
	}
	var alerts []string
	if warning != "" {
		alerts = append(alerts, warning)
	}
	if !split {
		if warnings := b.referenceWarnings(e); len(warnings) > 0 {
			ref := warnings[0]
			if len(warnings) > 1 {
				ref += fmt.Sprintf(" +%d a Info", len(warnings)-1)
			}
			alerts = append(alerts, ref)
		}
	}
	space := bodyHeight - len(left) - len(alerts) - 3 // route and two primary actions
	important := b.status != "" || b.backupFailed || b.busy
	if len(right) == 0 {
		rig := b.rigRows(true)
		if len(rig) > space && split && (muted || b.session.Offline) {
			header[0] += "  " + route
			route = ""
			space++
		}
		if len(rig) > 2 && (len(rig) > space || len(rig) == space && important) {
			index := 1 + min(1, b.draft.Index)
			rig = []string{rig[0], rig[index]}
		}
		left = append(left, rig...)
	}
	// Keep the history shortcuts visible when there is only one spare row.
	const keyRows = 2 + 1 + 1 // primary actions, stage keys, library keys
	sharedStage := false
	if route != "" {
		if important && len(left)+len(alerts)+3 == bodyHeight {
			route = ansi.Truncate(route, 14, "…") + "  " + status
		} else if (muted || b.session.Offline) && len(left)+len(alerts)+2+keyRows > bodyHeight {
			if keys := b.stageKeys(w - ansi.StringWidth(route) - 2); keys != "" {
				route += "  " + keys
				sharedStage = true
			}
		}
		left = append(left, route)
	}
	left = append(left, alerts...)
	if len(left)+2 < bodyHeight {
		left = append(left, status)
	}
	left = append(left, controls[:2]...)
	if !sharedStage && len(left) < bodyHeight {
		if stage := b.stageKeys(w); stage != "" {
			left = append(left, stage)
		}
	}
	for _, line := range controls[2:] {
		if len(left) >= bodyHeight {
			break
		}
		left = append(left, line)
	}
	if split {
		right = append(right, b.filePreview(e, bodyHeight-len(right))...)
		for len(left) < len(right) {
			left = append(left, "")
		}
		if len(left) < bodyHeight {
			// Join the horizontal rule to the existing pane separator.
			header = append(header, divider+border.Render(strings.Repeat("─", w)+"┬"+strings.Repeat("─", width-w-2)))
		}
		return append(header, joinPanes(left, right, w, width-w-3)...)
	}
	lines := append(header, left...)
	for i, line := range lines {
		lines[i] = ansi.Truncate(line, w, "…")
	}
	return lines
}
