package tui

import (
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"charm.land/bubbles/v2/viewport"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/assetcredit"
	"github.com/mopemope/fretty/internal/library"
)

type detailField struct{ label, value string }

type detailPage struct {
	heading string
	fields  []detailField
}

// Details are a snapshot of the selected catalog entry, independent of the
// draft stage. No file access or metadata lookup during rendering.
type entryDetails struct {
	credit     string
	pages      []detailPage
	page       int
	field, top int
	width      int
	rows       []string
}

func knownRole(value string) string {
	if value == "unknown" {
		return "Unknown"
	}
	return known(value)
}

func newEntryDetails(c *library.Catalog, e library.Entry) *entryDetails {
	return entryDetailsFor(c, e, nil)
}

// chooserEntryDetails checks Rig stages against the files this chooser
// scanned. A kind it never scans, such as IRs in Tones, stays Unchecked.
func chooserEntryDetails(info map[namChoice]library.Entry, e library.Entry) *entryDetails {
	c := &library.Catalog{Dir: filepath.Dir(e.Path)}
	scanned := make(map[string]bool)
	for _, other := range info {
		if other.Kind != "rig" {
			c.Entries = append(c.Entries, other)
			scanned[other.Kind] = true
		}
	}
	return entryDetailsFor(c, e, scanned)
}

// A nil scanned map treats the catalog as covering every stage kind.
func entryDetailsFor(c *library.Catalog, e library.Entry, scanned map[string]bool) *entryDetails {
	rel := c.RelativePath(e.Path)
	author := "Author"
	if e.Kind == "rig" {
		author = "Stage authors"
	}
	d := &entryDetails{pages: make([]detailPage, 1, 1+len(e.Stages))}
	switch e.CreditState {
	case assetcredit.Invalid:
		d.credit = "Credit could not be verified"
	case assetcredit.Verified:
		d.credit = "Verified import"
	default:
		if e.Kind == "nam" || e.Kind == "ir" {
			d.credit = "No credit"
			if e.Author != "" || e.Source != "" || e.License != "" {
				d.credit = "Embedded"
			}
		}
	}
	d.pages[0].fields = []detailField{
		{"Relative path", rel}, {author, e.Author}, {"Source", e.Source},
		{"Terms", e.License}, {"SHA256", e.Hash},
	}
	if e.Kind == "nam" {
		d.pages[0].fields = append(d.pages[0].fields, detailField{"Make", e.Make}, detailField{"Model", e.Model})
	}
	if e.Kind == "nam" || e.Kind == "ir" {
		d.pages[0].fields = append(d.pages[0].fields, detailField{"Role", assetRole(e)}, detailField{"Sample rate", rateHint(e)})
	}
	for i, stage := range e.Stages {
		path, lookup := stagePaths(e.Path, stage.Path)
		kind := "?"
		switch stage.Kind {
		case "nam", "ir":
			kind = strings.ToUpper(stage.Kind)
		}
		if e.Kind == "preset" {
			d.pages = append(d.pages, detailPage{
				heading: "Preset NAM",
				fields:  []detailField{{"Path from preset", path}, {"Author", ""}, {"Source", ""}, {"Terms", ""}, {"Saved SHA256", ""}},
			})
			continue
		}
		status := stageHashStatus(c, stage, lookup)
		if scanned != nil && !scanned[stage.Kind] && status == "Missing" {
			status = "Unchecked"
		}
		d.pages = append(d.pages, detailPage{
			heading: fmt.Sprintf("Stage %d/%d %s %s  %s", i+1, len(e.Stages), branchLabel(stage.Branch), kind, status),
			fields: []detailField{
				{"Path from Rig", path}, {"Author", stage.Author}, {"Source", stage.Source},
				{"Terms", stage.License}, {"Saved SHA256", stage.SHA256}, {"Role", knownRole(stage.Role)},
			},
		})
	}
	return d
}

// Match saved ../ references against the catalog without I/O during rendering.
func sameStageFile(rig, asset, hash string, selected library.Entry) bool {
	if hash != "" && selected.Hash != "" && !strings.EqualFold(hash, selected.Hash) {
		return false
	}
	if asset == selected.Path {
		return true
	}
	_, lookup := stagePaths(rig, asset)
	return lookup != "" && lookup == selected.Path
}

// LoadRig prefixes relative references with the Rig directory. Preserve
// their spelling: cleaning "absent/../amp.nam" could match an unrelated
// catalog entry even though the original reference cannot be opened.
func stagePaths(rig, asset string) (display, lookup string) {
	// Remove only the shared directory prefix. filepath.Rel would also
	// clean the asset suffix, hiding invalid references in the display.
	if !filepath.IsAbs(rig) || !filepath.IsAbs(asset) {
		return "", ""
	}
	dir, _ := filepath.Split(rig)
	up := 0
	for !strings.HasPrefix(asset, dir) {
		dir, _ = filepath.Split(strings.TrimSuffix(dir, "/"))
		up++
	}
	reference := strings.TrimPrefix(asset, dir)
	display = strings.Repeat("../", up) + reference
	// A trailing slash or dot requires a directory, never a regular asset.
	if _, file := filepath.Split(asset); file == "" || file == "." || file == ".." {
		return display, ""
	}
	seenDir := false
	for part := range strings.SplitSeq(reference, "/") {
		switch part {
		case "", ".":
		case "..":
			if seenDir {
				return display, ""
			}
		default:
			seenDir = true
		}
	}
	return display, filepath.Clean(asset)
}

// Use only the catalog snapshot. A missing entry may also be outside the
// scan root or skipped, so do not report the file as deleted.
func stageHashStatus(c *library.Catalog, stage library.SavedStage, path string) string {
	if stage.SHA256 == "" {
		return "No SHA"
	}
	if path == "" {
		return "Unchecked"
	}
	for i := range c.Entries {
		e := &c.Entries[i]
		if e.Path == path && e.Kind == stage.Kind && e.Kind != "rig" && e.Hash != "" {
			if strings.EqualFold(stage.SHA256, e.Hash) {
				return "SHA OK"
			}
			return "SHA mismatch"
		}
	}
	return "Missing"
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
		value := d.pages[d.page].fields[d.field].value
		switch {
		case strings.TrimSpace(value) == "":
			value = "Unknown"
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

func scrollTop(key string, top, n, last int) int {
	switch key {
	case "up":
		top = max(0, top-1)
	case "down":
		top = min(top+1, last)
	case "pgup":
		top = max(0, top-n)
	case "pgdown":
		top = min(top+n, last)
	case "home":
		top = 0
	case "end":
		top = last
	}
	return top
}

func (d *entryDetails) move(key string, w, height int) {
	n := d.layout(w, height)
	field := d.field
	count := len(d.pages[d.page].fields)
	switch key {
	case "[", "]":
		delta := 1
		if key == "[" {
			delta = -1
		}
		page := (d.page + delta + len(d.pages)) % len(d.pages)
		if page != d.page {
			d.page, d.top, d.rows = page, 0, nil
			field = min(field, len(d.pages[page].fields)-1)
		}
	case "left":
		field = (field + count - 1) % count
	case "right":
		field = (field + 1) % count
	case "1", "2", "3", "4", "5", "6", "7", "8":
		if index := int(key[0] - '1'); index < count {
			field = index
		}
	default:
		v := viewport.New(viewport.WithWidth(w), viewport.WithHeight(n))
		v.SetContentLines(d.rows)
		v.SetYOffset(d.top)
		switch key {
		case "up":
			v.ScrollUp(1)
		case "down":
			v.ScrollDown(1)
		case "pgup":
			v.PageUp()
		case "pgdown":
			v.PageDown()
		case "home":
			v.GotoTop()
		case "end":
			v.GotoBottom()
		}
		d.top = v.YOffset()
	}
	if field != d.field {
		d.field, d.top, d.rows = field, 0, nil
	}
}

func (b *browser) detailLines(title string, w, height int) []string {
	d := b.details
	n := d.layout(w, height)
	// Keep the original bytes, including spaces at wrap boundaries.
	end := min(d.top+n, len(d.rows))
	lines := make([]string, n+5)
	lines[0] = title
	name := d.pages[d.page].heading
	if d.page == 0 && name == "" {
		e := b.entry()
		name = fmt.Sprintf("Details %d/%d %s %q", b.cursor+1, len(b.ids), e.Kind, e.Name)
	}
	lines[1] = detailPrefix(name, w)
	if len(lines[1]) < len(name) {
		lines[1] = detailPrefix(lines[1], w-1) + "…"
	}
	fields := d.pages[d.page].fields
	lines[2] = fmt.Sprintf("%d/%d %s", d.field+1, len(fields), fields[d.field].label)
	if len(d.rows) > n {
		lines[2] += fmt.Sprintf("  %d/%d lines", d.top+1, len(d.rows))
	}
	copy(lines[3:], d.rows[d.top:end])
	lines[n+3] = "1 Path 2 By 3 Source 4 Terms 5 SHA"
	if len(fields) == 8 {
		lines[n+3] = "1–5 Details 6 Make 7 Model 8 Role"
	}
	if d.page == 0 && d.credit != "" && (d.field == 0 || b.pack != nil) {
		lines[n+3] = d.credit
	}
	lines[n+4] = "←→ Field ↑↓ Scroll PgUp/Dn Esc Back"
	if len(d.pages) > 1 {
		lines[n+4] = "[] Stage ←→ Field ↑↓ Scroll Esc Back"
	}
	return lines
}
