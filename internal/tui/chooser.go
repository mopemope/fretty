package tui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

// AmpPort belongs to one stopped-switch loop. Only the terminal event loop
// publishes Next. Workers receive immutable arguments and return messages.
type AmpPort struct {
	Dir, Disabled, Notice string
	BPM                   int
	Prepare               func(config.Preset, string) (*dsp.Mono, error)
	Next                  *AmpRestart
	cache                 library.NAMCache
}

type AmpRestart struct {
	Preset config.Preset
	Mono   *dsp.Mono
	BPM    int
}

type namChoice struct{ path, hash string }

var localNAM = namChoice{path: "Open local .nam…"}
var dryNAM = namChoice{path: "Use dry input"}

type searchableNAM struct {
	choice namChoice
	label  string
}

func newSearchableNAM(path, hash string) searchableNAM {
	label := filepath.Base(filepath.Dir(path)) + "/" + filepath.Base(path)
	return searchableNAM{namChoice{path, hash}, strings.ToLower(label)}
}

type chooser struct {
	cancel                               context.CancelFunc
	entries                              []searchableNAM
	visible                              []namChoice
	selected                             namChoice
	query, editing, text, status, folder string
	input                                fieldInput
	list                                 rows[namChoice]
	wait                                 spinner.Model
	tab                                  int
	rig, scanned                         bool
	cache                                library.NAMCache
	scanning, loading                    bool
	id                                   uint64
}
type scanResult struct {
	id      uint64
	owner   *chooser
	entries []searchableNAM
	cache   library.NAMCache
	folder  string
}
type captureResult struct {
	owner *chooser
	id    uint64
	next  AmpRestart
	err   error
}

func (p *panel) openChooser() tea.Cmd {
	p.menuOpen = false
	p.chooser = &chooser{rig: p.browser != nil, wait: spinner.New()}
	if p.amp != nil && p.amp.Disabled != "" {
		return nil
	}
	return p.scanNAM()
}

func (p *panel) closeChooser() {
	if c := p.chooser; c != nil && c.cancel != nil {
		c.cancel()
	}
	p.chooser = nil
}

func (p panel) scanNAM() tea.Cmd {
	c := p.chooser
	var dir string
	cache := c.cache
	if c.rig {
		dir, _ = p.browser.session.NAMFolder()
	} else {
		dir, cache = p.amp.Dir, p.amp.cache
	}
	if c.scanning {
		return nil
	}
	parent := p.scanCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	c.cancel = cancel
	c.scanning = true
	c.id++
	id := c.id
	c.status = "Scanning…"
	return func() tea.Msg {
		defer cancel()
		if ctx.Err() != nil {
			return nil
		}
		result := scanResult{owner: c, id: id, cache: cache}
		if dir == "" {
			result.folder = "model_dir unset"
			return result
		}
		catalog, next, err := cache.Scan(ctx, dir)
		if ctx.Err() != nil {
			return nil
		}
		if err != nil {
			result.folder = "model_dir unavailable: " + cleanLabel(err.Error())
			return result
		}
		result.cache = next
		result.entries = make([]searchableNAM, 0, len(catalog.Entries))
		for _, e := range catalog.Entries {
			result.entries = append(result.entries, newSearchableNAM(e.Path, e.Hash))
		}
		if len(result.entries) == 0 {
			result.folder = "No usable NAM files"
		}
		return result
	}
}

func (c *chooser) filter() {
	c.visible = slices.Grow(c.visible[:0], len(c.entries)+2)
	query := strings.ToLower(c.query)
	for _, e := range c.entries {
		if strings.Contains(e.label, query) {
			c.visible = append(c.visible, e.choice)
		}
	}
	if !c.rig {
		c.visible = append(c.visible, localNAM, dryNAM)
	}
	if !slices.Contains(c.visible, c.selected) {
		c.selected = namChoice{}
	}
}

func (p panel) finishScan(msg scanResult) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c != nil && c == msg.owner && c.scanning && c.id == msg.id {
		initial := !c.scanned
		c.scanned = true
		c.scanning = false
		c.cancel = nil
		if c.rig {
			c.cache = msg.cache
		} else {
			p.amp.cache = msg.cache
		}
		c.visible = nil
		c.entries, c.folder, c.status = msg.entries, msg.folder, ""
		c.filter()
		c.list.reset(c.visible)
		if initial && len(c.visible) > 0 {
			c.selected = c.visible[0]
		} else if !initial && c.selected.path == "" {
			c.status = "Selection changed · ↑↓ to select"
		}
	}
	return p, nil
}

func (p panel) finishCapture(msg captureResult) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c == nil || c != msg.owner || !c.loading || c.id != msg.id || p.blurred || p.small() {
		return p, nil
	}
	c.loading = false
	p.refreshRecording()
	if p.take.Busy() {
		c.status = "Stop recording and wait for save"
		return p, nil
	}
	if msg.err != nil {
		c.status = cleanLabel(msg.err.Error())
		if c.selected.hash != "" {
			c.status = "F5 Rescan · " + c.status
		}
		return p, nil
	}
	p.amp.Next = &msg.next
	p.quitting = true
	return p, tea.Quit
}

func (p panel) chooserKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := p.chooser
	key := msg.Keystroke()
	if key == "ctrl+c" || key == "q" && c.editing == "" {
		p.mute(true)
		p.closeChooser()
		p.quitting = true
		return p, tea.Quit
	}
	if key == "esc" {
		if c.editing != "" {
			c.editing = ""
			return p, nil
		}
		p.closeChooser()
		return p, nil
	}
	if key == "m" && c.editing == "" {
		p.mute(true)
		if c.scanning {
			c.cancel()
			c.cancel = nil
			c.scanning = false
			c.status = "Scan canceled · F5 Rescan"
		}
		if c.loading {
			c.loading = false
			c.status = "Canceled"
		}
		return p, nil
	}
	if c.loading || p.amp != nil && p.amp.Disabled != "" || msg.IsRepeat && key == "enter" {
		return p, nil
	}
	if c.editing == "" {
		switch key {
		case "tab", "right", "shift+tab", "left":
			step := 1
			if key == "shift+tab" || key == "left" {
				step = -1
			}
			c.tab = (c.tab + step + len(toneTabs)) % len(toneTabs)
			return p, nil
		case "f5":
			c.tab = 0
			return p, p.scanNAM()
		}
	}
	if c.scanning && c.tab == 0 {
		return p, nil
	}
	if key == "enter" && c.editing != "Search" {
		p.refreshRecording()
		if p.take.Busy() {
			c.status = "Stop recording and wait for save"
			return p, nil
		}
	}
	if c.tab != 0 {
		if c.tab == 2 && key == "enter" && c.rig {
			p.closeChooser()
			p.openLibrary(false)
		}
		return p, nil
	}
	choice := c.selected
	if c.editing != "" {
		switch key {
		case "enter":
			if c.editing == "Search" {
				c.query = c.text
				c.filter()
				c.list.reset(c.visible)
				c.selected = namChoice{}
				if len(c.visible) > 0 && c.visible[0].hash != "" {
					c.selected = c.visible[0]
				}
				c.editing = ""
				return p, nil
			}
			if c.text == "" {
				return p, nil
			}
			c.editing = ""
			return p.loadCapture(c.text, "")
		default:
			c.text = c.input.edit(c.text, msg, 4096)
		}
		return p, nil
	}
	switch key {
	case "up", "down", "home", "end":
		if len(c.visible) > 0 {
			i := c.list.move(msg, slices.Index(c.visible, c.selected), max(1, p.height-6))
			c.selected = c.visible[i]
			c.status = ""
		}
	case "/":
		if !p.muted {
			p.pendingInput = &msg
			return p, nil
		}
		c.editing, c.text, c.status = "Search", c.query, ""
	case "enter":
		if choice == localNAM {
			if !p.muted {
				p.pendingInput = &msg
				return p, nil
			}
			c.editing, c.text, c.status = "Path", "", ""
			return p, nil
		}
	}
	if key != "enter" || choice.path == "" {
		return p, nil
	}
	if c.rig {
		return p.openRigTone(choice)
	}
	if choice == dryNAM {
		return p.loadCapture("", "")
	}
	return p.loadCapture(choice.path, choice.hash)
}

func (p panel) loadCapture(path, hash string) (tea.Model, tea.Cmd) {
	c := p.chooser
	p.mute(true)
	c.id++
	c.loading, c.status = true, "Preparing…  Esc Cancel"
	in, out := p.controls.GainTargets()
	result := captureResult{owner: c, id: c.id, next: AmpRestart{BPM: p.bpm, Preset: config.Preset{InputDB: in, OutputDB: out}}}
	prepare := p.amp.Prepare
	return p, func() tea.Msg {
		if path != "" {
			result.next.Preset.ModelFile, result.err = config.ExplicitModelPath(path)
			if result.err != nil {
				return result
			}
		}
		result.next.Mono, result.err = prepare(result.next.Preset, hash)
		return result
	}
}

// Hand off to the existing stage picker without applying a draft or replacing
// the running chain. Its credits and target IDs belong to the Library snapshot.
func (p panel) openRigTone(choice namChoice) (tea.Model, tea.Cmd) {
	b := p.browser
	packs := b.session.TonePacks("nam")
	for folder, pack := range packs {
		for row, e := range pack.Entries {
			if e.Path == choice.path && e.Hash == choice.hash {
				p.closeChooser()
				p.openLibrary(false)
				if b.prompt == "" {
					b.openPack(p.currentPreset())
					b.pack.kind, b.pack.packs, b.pack.folder, b.pack.row = "nam", packs, folder, row
					b.pack.filter("")
				}
				return p, nil
			}
		}
	}
	p.chooser.status = "Refresh Library first · i then F5"
	return p, nil
}

var toneTabs = [...]string{"My Tones", "Get NAM", "Edit Rig"}

func toneLabel(e namChoice, w int) string {
	if e.hash == "" {
		return e.path
	}
	parent := cleanLabel(filepath.Base(filepath.Dir(e.path)))
	label := cleanLabel(filepath.Base(e.path))
	return ansi.Truncate(label, w-3-min(w/3, ansi.StringWidth(parent)), "…") + " · " + parent
}

func (p panel) chooserLines(w int, state string) []string {
	c := p.chooser
	current := p.name
	if !p.hasEffects || p.controls.Bypassed() {
		current = "Dry"
	}
	title := "Tones  " + state
	if c.editing == "" && p.pendingInput == nil {
		title += "  m Mute"
	}
	lines := []string{title, "Playing: " + current}
	if p.amp != nil && p.amp.Disabled != "" {
		return append(lines, "Switching unavailable", p.amp.Disabled, "Restart with fretty tui", "without these options", "Esc Back")
	}
	if p.take.Busy() || p.take.Err != nil {
		if rec := p.recordingLines(w); len(rec) > 0 {
			lines = append(lines, strings.TrimSuffix(rec[0], "  v Stop"))
		}
	}
	if p.pendingInput != nil {
		return append(lines, "m Mute before typing", "Enter / Esc Cancel")
	}
	tabs := toneTabs
	tabs[c.tab] = "[" + tabs[c.tab] + "]"
	lines = append(lines, strings.Join(tabs[:], " ")+"  Tab")
	switch c.tab {
	case 1:
		return append(lines, "Download a .nam yourself from", "www.tone3000.com · Check terms", "Save in your NAM folder (model_dir)", "F5 Rescan  Esc Back")
	case 2:
		if !c.rig {
			return append(lines, "No Rig Library in this session", "fretty tui --library", "Esc Back")
		}
		return append(lines, "Edit stages in Rig Library", "Enter Open muted  Esc Back")
	}
	if c.editing != "" {
		action := "Enter Search  Esc Cancel"
		if c.editing == "Path" {
			action = "Enter Load muted  Esc Cancel"
			lines = append(lines, "Cabinet unknown · no IR added")
		}
		return append(lines, c.editing, c.input.view(c.text, w), action)
	}
	status := "Cabinet unknown · no IR added"
	switch {
	case c.scanning || c.loading:
		status = c.wait.View() + " " + c.status
	case c.status != "":
		status = c.status
	case c.folder != "":
		status = c.folder
	case c.query != "":
		status = "Search: " + cleanLabel(c.query)
		if len(c.visible) == 0 || c.visible[0].hash == "" {
			status = "No matches · / Search"
		}
	}
	lines = append(lines, status)
	n := min(p.height-len(lines)-2, len(c.visible))
	if n > 0 {
		width := w
		if w >= minPaneWidth {
			width = (w - 3) / 2
		}
		left := c.list.lines(slices.Index(c.visible, c.selected), width, n, toneLabel)
		if width < w && len(c.selected.hash) == 64 {
			right := []string{"Candidate", cleanLabel(filepath.Base(c.selected.path)), cleanLabel(filepath.Dir(c.selected.path)), "SHA256", c.selected.hash[:32], c.selected.hash[32:]}
			if p.height-len(lines)-2 >= len(right) && len(left) < len(right) {
				left = append(left, make([]string, len(right)-len(left))...)
			}
			left = joinPanes(left, right, width, w-width-3)
		}
		lines = append(lines, left...)
	}
	if c.loading || c.scanning {
		return append(lines, "Esc Cancel")
	}
	action := "Load muted"
	switch {
	case c.rig:
		action = "Choose stage"
	case c.selected == localNAM && !p.muted:
		action = ""
	case c.selected == localNAM:
		action = "Type path"
	}
	back := binding("Esc", "Back")
	footer := shortHelp(back)
	if action == "" {
		footer = shortHelp(binding("m", "Mute before typing"), back)
	} else if c.selected.path != "" {
		footer = shortHelp(binding("Enter", action), back)
	}
	lines = append(lines, shortHelp(binding("↑↓", "Select"), binding("/", "Search"), binding("F5", "Rescan")))
	return append(lines, footer)
}
