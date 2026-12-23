package tui

import (
	"context"
	"errors"
	"path/filepath"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/library"
)

// downloadList is the Get NAM list of .nam files found in the download folder.
// The last row (index len(downloads)) is always Open local .nam….
type downloadList struct {
	downloads        []library.Download
	zips             int
	downloadErr      string
	downloadRow      int
	downloadsScanned bool
	scanning         bool
	id               uint64
}

// downloadResult carries one finished download scan back to its chooser.
type downloadResult struct {
	owner     *chooser
	id        uint64
	downloads []library.Download
	zips      int
	err       error
}

// scanDownloads lists the download folder asynchronously. An empty DownloadDir
// means unavailable and is never scanned.
func (p panel) scanDownloads() tea.Cmd {
	c := p.chooser
	if c == nil || c.rig || c.dl.scanning || p.amp.tone3000Fixture != nil {
		return nil
	}
	c.status = ""
	dir := p.amp.DownloadDir
	if dir == "" {
		c.dl = downloadList{downloadsScanned: true, downloadErr: "Download folder unavailable"}
		return nil
	}
	parent := p.scanCtx
	if parent == nil {
		parent = context.Background()
	}
	c.dl.scanning = true
	c.dl.id++
	id := c.dl.id
	return func() tea.Msg {
		if parent.Err() != nil {
			return nil
		}
		nams, zips, err := library.ScanDownloads(parent, dir)
		return downloadResult{owner: c, id: id, downloads: nams, zips: zips, err: err}
	}
}

// scanDownloadsOnce starts the first scan when Get NAM is shown.
func (p panel) scanDownloadsOnce() tea.Cmd {
	if c := p.chooser; c == nil || c.tab != tabGet || c.dl.downloadsScanned || c.dl.scanning {
		return nil
	}
	return p.scanDownloads()
}

func (p panel) finishDownloads(msg downloadResult) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c == nil || c != msg.owner || !c.dl.scanning || c.dl.id != msg.id {
		return p, nil
	}
	old := c.dl
	c.dl = downloadList{downloadsScanned: true, id: c.dl.id, downloads: msg.downloads, zips: msg.zips}
	if msg.err != nil {
		c.dl.downloads, c.dl.zips, c.dl.downloadErr = nil, 0, "Download folder unavailable"
		if errors.Is(msg.err, library.ErrDownloadEntries) {
			c.dl.downloadErr = "Download folder has too many entries"
		}
	}
	if old.downloadsScanned {
		row := -1
		if old.downloadRow == len(old.downloads) {
			row = len(c.dl.downloads)
		} else if old.downloadRow >= 0 {
			prev := old.downloads[old.downloadRow]
			for i, d := range c.dl.downloads {
				if prev.Path == d.Path && prev.Mod.Equal(d.Mod) {
					row = i
					break
				}
			}
		}
		c.dl.downloadRow = row
	}
	return p, nil
}

// downloadKey handles the Get NAM list keys. The last row falls through to the
// existing Open local .nam… behavior.
func (p panel) downloadKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd, bool) {
	c := p.chooser
	last := len(c.dl.downloads)
	switch msg.Keystroke() {
	case "up", "down", "home", "end":
		row := c.dl.downloadRow
		switch msg.Keystroke() {
		case "up":
			row--
		case "down":
			row++
		case "home":
			row = 0
		case "end":
			row = last
		}
		c.dl.downloadRow = max(0, min(row, last))
		c.status = ""
		return p, nil, true
	case "enter":
		if c.dl.downloadRow < 0 {
			return p, nil, true
		}
		if c.dl.downloadRow < last {
			m, cmd := p.loadCapture(c.dl.downloads[c.dl.downloadRow].Path, "")
			return m, cmd, true
		}
	}
	return p, nil, false
}

// The list is limited to ten files. Different filenames can look identical
// after replacing control characters, even without truncation.
func (d *downloadList) rank(i int) toneRank {
	name := cleanLabel(filepath.Base(d.downloads[i].Path))
	for j, item := range d.downloads {
		if j != i && cleanLabel(filepath.Base(item.Path)) == name {
			return toneRank{number: i + 1, duplicate: true}
		}
	}
	return toneRank{number: i + 1}
}

// downloadLines renders the Get NAM list below the TONE3000 line.
func (p panel) downloadLines(lines []string, w int) []string {
	c := p.chooser
	d := &c.dl
	if c.loading {
		return append(lines, c.status)
	}
	var footer []string
	if d.downloadRow < 0 {
		footer = append(footer, "↑↓ Select again  F5 Rescan")
	} else if d.downloadErr == "" && d.downloadsScanned {
		footer = append(footer, "Enter Try muted  F5 Rescan")
	} else {
		footer = append(footer, "Enter Open local .nam…  F5 Rescan")
	}
	footer = append(footer, "After trial: o then k to keep")
	if c.status != "" {
		footer = append([]string{c.status}, footer...)
	}
	if d.scanning || !d.downloadsScanned {
		return append(lines, "Scanning…", "Esc Back")
	}
	var rows []string
	switch {
	case d.downloadErr != "":
		rows = append(rows, d.downloadErr)
	case len(d.downloads) == 0 && d.zips > 0:
		rows = append(rows, "Unzip first, then F5")
	case len(d.downloads) == 0:
		rows = append(rows, "No .nam in the download folder")
	}
	for i, item := range d.downloads {
		rows = append(rows, rankedLabel("", cleanLabel(filepath.Base(item.Path)), "", d.rank(i), w-2))
	}
	rows = append(rows, "Open local .nam…")
	pick := d.downloadRow + len(rows) - len(d.downloads) - 1
	// Keep the selected row visible in the space left under the header and footer.
	room := max(1, p.height-len(lines)-len(footer))
	start := max(0, min(pick-room+1, len(rows)-room))
	for i := start; i < min(start+room, len(rows)); i++ {
		prefix := "  "
		if d.downloadRow >= 0 && i == pick {
			prefix = "› "
		}
		lines = append(lines, prefix+ansi.Truncate(rows[i], max(1, w-2), "…"))
	}
	return append(lines, footer...)
}
