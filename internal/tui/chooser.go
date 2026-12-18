package tui

import (
	"context"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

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
var dryNAM = namChoice{path: "BYPASS"}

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
	scanning, loading                    bool
	id                                   uint64
}
type scanResult struct {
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
	p.chooser = &chooser{}
	if p.amp.Disabled != "" {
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
	dir, cache := p.amp.Dir, p.amp.cache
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
	c.status = "Scanning…"
	return func() tea.Msg {
		defer cancel()
		if ctx.Err() != nil {
			return nil
		}
		result := scanResult{owner: c, cache: cache}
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
	c.visible = append(c.visible, localNAM, dryNAM)
	if !slices.Contains(c.visible, c.selected) {
		c.selected = namChoice{}
	}
}

func (p panel) finishScan(msg scanResult) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c != nil && c == msg.owner {
		initial := c.visible == nil
		c.scanning = false
		c.cancel = nil
		p.amp.cache = msg.cache
		c.visible = nil
		c.entries, c.folder, c.status = msg.entries, msg.folder, ""
		c.filter()
		if initial {
			c.selected = c.visible[0]
		} else if c.selected.path == "" {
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
		if c.loading {
			c.loading = false
			c.status = "Canceled"
		}
		return p, nil
	}
	if c.loading || c.scanning || p.amp.Disabled != "" || msg.IsRepeat && key == "enter" {
		return p, nil
	}
	if key == "enter" && c.editing != "Search" {
		p.refreshRecording()
		if p.take.Busy() {
			c.status = "Stop recording and wait for save"
			return p, nil
		}
	}
	choice := c.selected
	if c.editing != "" {
		switch key {
		case "backspace":
			_, size := utf8.DecodeLastRuneInString(c.text)
			c.text = c.text[:len(c.text)-size]
		case "enter":
			if c.editing == "Search" {
				c.query = c.text
				c.filter()
				c.selected = c.visible[0]
				c.editing = ""
				return p, nil
			}
			if c.text == "" {
				return p, nil
			}
			c.editing = ""
			return p.loadCapture(c.text, "")
		default:
			if len(c.text)+len(msg.Text) <= 4096 {
				c.text += msg.Text
			}
		}
		return p, nil
	}
	switch key {
	case "up", "down":
		i := slices.Index(c.visible, c.selected)
		if key == "down" {
			i++
		} else {
			i--
		}
		c.selected = c.visible[max(0, min(i, len(c.visible)-1))]
		c.status = ""
	case "f5":
		return p, p.scanNAM()
	case "/":
		if !p.muted {
			c.status = "m Mute before typing"
			return p, nil
		}
		c.editing, c.text, c.status = "Search", c.query, ""
	case "enter":
		if choice == localNAM {
			if !p.muted {
				c.status = "m Mute before typing"
				return p, nil
			}
			c.editing, c.text, c.status = "Path", "", ""
			return p, nil
		}
	}
	if key != "enter" || choice.path == "" {
		return p, nil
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

func (p panel) chooserLines(w int, state string) []string {
	c := p.chooser
	current := p.name
	if !p.hasEffects || p.controls.Bypassed() {
		current = "BYPASS"
	}
	title := "Choose NAM  " + state
	if c.editing == "" {
		title += "  m Mute"
	}
	lines := []string{title, "Current: " + current}
	if p.amp.Disabled != "" {
		return append(lines, "Switching unavailable", p.amp.Disabled, "Restart with fretty tui", "without these options", "Esc Back")
	}
	if c.editing != "" {
		text := cleanLabel(c.text)
		action := "Enter Search  Esc Cancel"
		if c.editing == "Path" {
			action = "Enter Load muted  Esc Cancel"
			lines = append(lines, "Cabinet unknown · no IR added")
		}
		return append(lines, c.editing, ansi.TruncateLeft(text, max(0, ansi.StringWidth(text)-w+1), "…"), action)
	}
	name := func(e namChoice) string { return cleanLabel(filepath.Base(e.path)) }
	selected := "—"
	if c.selected.path != "" {
		selected = name(c.selected)
	}
	lines = append(lines, "Selected: "+selected)
	if c.status != "" {
		lines = append(lines, c.status)
	} else if c.folder != "" {
		lines = append(lines, c.folder)
	} else if c.query != "" {
		lines = append(lines, "Search: "+cleanLabel(c.query))
	} else {
		lines = append(lines, "Cabinet unknown · no IR added")
	}
	if p.take.Busy() || p.take.Err != nil {
		rec := p.recordingLines(w)
		if len(rec) > 0 {
			lines = append(lines, strings.TrimSuffix(rec[0], "  v Stop"))
		}
	}
	rows := p.height - len(lines) - 2
	first := max(0, slices.Index(c.visible, c.selected)-rows+1)
	for _, e := range c.visible[first:min(first+rows, len(c.visible))] {
		mark := "  "
		if e == c.selected {
			mark = "› "
		}
		label := name(e)
		if e.hash != "" {
			parent := cleanLabel(filepath.Base(filepath.Dir(e.path)))
			label = ansi.Truncate(label, w-5-min(w/3, ansi.StringWidth(parent)), "…") + " · " + parent
		}
		lines = append(lines, mark+label)
	}
	action := "Enter Load muted  Esc Back"
	if c.selected == localNAM {
		action = "Enter Type path  Esc Back"
	}
	if c.loading || c.scanning {
		return append(lines, "Esc Cancel")
	}
	if c.selected.path == "" {
		action = "Esc Back"
	}
	if !p.muted && c.selected == localNAM {
		action = "m Mute before typing  Esc Back"
	}
	return append(lines, "↑↓ Select  / Search  F5 Rescan", action)
}
