package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
)

// One heading and seven rows leave room for the live status and navigation
// even at the minimum terminal size (38 x 10).
type keyPage struct {
	title string
	rows  []string
}

var libraryKeys = [...]keyPage{
	{"Key bindings", []string{
		"Tab Next tab Shift+Tab Prev ↑↓ Pick",
		"PgUp/PgDn Home/End First/Last",
		"/ Search f Fav a Details F9 Similar",
		"g Favorites o Recent F4 Proposals",
		"2 Searches 3 Recent F2 Paths",
		"F3 Skips F5 Scan F6 Folder Variants",
	}},
	{"Search history (while typing /)", []string{
		"↑↓ Select  Enter Confirm  Esc Back",
		"Delete   Remove selected search",
		"Ctrl+D   Clear current tab",
		"Ctrl+X   Clear all tabs",
		"Ctrl+Z / Ctrl+Y  Undo / Redo",
		"Ctrl+P  Purge queries and history",
		"Purge also clears undo/redo",
	}},
	{"Recent selections · History", []string{
		"Delete   Remove selected entry",
		"Ctrl+D   Clear type (ALL for all)",
		"Ctrl+X   Clear all tabs",
		"Ctrl+U / Ctrl+R  Undo / Redo",
		"Ctrl+P   Purge including undo/redo",
		"y Delete   n / Esc Back",
		"Files and ★ stay",
	}},
	{"Draft Rig", []string{
		"←→ Stage Enter Replace / Load Rig",
		"+ Add  x Remove  d Copy  h / l Move",
		"n NAM role  z NAM size / IR role",
		"w Branch c Mixer j Pitch J Drive 2x",
		"[ ] Fine trim ±0.5 dB (Rig match)",
		"u / Ctrl+Z Undo  Ctrl+Y Redo",
		"r Rename  s Save As  F8 Signal flow",
	}},
	{"Details and mixer", []string{
		"a Info ←→ Field 6 Make 7 Model []",
		"↑↓ Scroll  PgUp/PgDn Page",
		"Home/End  Esc Back  F7 TONE3000",
		"c Mixer  Tab Switch sides",
		"↑↓ Field  ←→ Value  + / - Coarse",
		"0 Reset  Enter Confirm  Esc Back",
		"r Retry saving library state",
	}},
	{"First NAM", []string{
		"No NAM needed for dry play",
		"Add your first NAM",
		"F2 Find the config file",
		"Above [audio] in config.toml",
		`model_dir = "models"`,
		"Create models beside the config",
		"F5 Rescan after setup",
	}},
	{"Rig slots", []string{
		"F11 Rig slots / : Assign Rig",
		"1–3 / ↑↓ Pick  Enter Assign",
		"Delete Clear  y Confirm  Esc Back",
		"r Recall to draft (offline)",
		"In Amp, F11 then Enter recalls muted",
		"F5 Scan if Missing or Changed",
		"Select the Rig and assign it again",
	}},
}

func (b *browser) keyPage(number int) keyPage {
	page := libraryKeys[number-1]
	if number == 1 {
		mode := "v Preview p Apply Esc/i Back q Quit"
		if b.session.Offline {
			mode = "Esc / q Quit"
		}
		page.rows = append(page.rows, mode)
	}
	return page
}

func (b *browser) helpLines(title string, w, height int) []string {
	if b.helpSearch != nil {
		return b.helpSearch.lines(title, w, height)
	}
	page := b.keyPage(b.helpPage)
	lines := []string{title, fmt.Sprintf("%d/%d  %s", b.helpPage, len(libraryKeys), page.title)}
	lines = append(lines, page.rows...)
	return append(lines, shortHelp(binding("Arrows", "Page"), binding("/", "Search"), binding("? Esc", "Back")))
}

func (b *browser) moveHelp(key string) {
	page := b.helpPage
	switch key {
	case "/":
		b.helpSearch = &keySearch{}
		b.filterHelp()
		return
	case "?", "esc":
		b.helpPage = 0
		return
	case "up", "left", "pgup":
		page = max(1, page-1)
	case "down", "right", "pgdown":
		page = min(len(libraryKeys), page+1)
	case "home":
		page = 1
	case "end":
		page = len(libraryKeys)
	default:
		if len(key) == 1 && key[0] >= '1' && int(key[0]) <= '0'+len(libraryKeys) {
			page = int(key[0] - '0')
		}
	}
	b.showHelpPage(page)
}

func (b *browser) showHelpPage(page int) {
	if b.helpPage != page {
		b.helpPage = page
		b.session.RememberHelpPage(page)
		b.saveSelection("")
	}
}

// Help searches are transient and never enter the asset search history.
type keySearch struct {
	input  fieldInput
	list   rows[keyHit]
	query  string
	cursor int
	hits   []keyHit
}

type keyHit struct {
	page int
	row  string
}

func (b *browser) filterHelp() {
	s := b.helpSearch
	s.cursor, s.hits = 0, s.hits[:0]
	terms := strings.Fields(strings.ToLower(s.query))
	for i := range libraryKeys {
		page := b.keyPage(i + 1)
		for _, row := range page.rows {
			text := strings.ToLower(page.title + " " + row)
			match := true
			for _, term := range terms {
				if !strings.Contains(text, term) {
					match = false
					break
				}
			}
			if match {
				s.hits = append(s.hits, keyHit{i + 1, row})
			}
		}
	}
	s.list.reset(s.hits)
}

func (b *browser) searchHelp(msg tea.KeyPressMsg) {
	key := msg.Keystroke()
	s := b.helpSearch
	switch key {
	case "esc":
		b.helpSearch = nil
	case "enter":
		if len(s.hits) > 0 {
			b.helpSearch = nil
			b.showHelpPage(s.hits[s.cursor].page)
		}
	case "up", "down":
		s.cursor = s.list.move(msg, s.cursor, 1)
	default:
		// Moving the text cursor keeps the selected hit.
		b.editHelpQuery(msg)
	}
}

func (b *browser) editHelpQuery(msg tea.Msg) {
	s := b.helpSearch
	before := s.query
	s.query = s.input.edit(s.query, msg, library.QueryInputLimit)
	if s.query != before {
		b.filterHelp()
	}
}

func (s *keySearch) lines(title string, w, height int) []string {
	lines := []string{title, "Search / " + s.input.view(s.query, w-9)}
	if len(s.hits) == 0 {
		lines = append(lines, "No matching keys")
	} else {
		page := s.hits[s.cursor].page
		heading := fmt.Sprintf("%d/%d  %s", s.cursor+1, len(s.hits), libraryKeys[page-1].title)
		lines = append(lines, ansi.Truncate(heading, w, "…"))
		n := min(max(1, height-4), len(s.hits))
		lines = append(lines, s.list.lines(s.cursor, w, n, func(hit keyHit, _ int) string {
			return fmt.Sprint(hit.page) + " " + strings.Join(strings.Fields(hit.row), " ")
		})...)
	}
	return append(lines, shortHelp(binding("↑↓", "Select"), binding("Enter", "Open"), binding("Esc", "Back")))
}
