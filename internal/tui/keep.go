package tui

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty.go/internal/assetcredit"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/toneplan"
)

// Audition travels with the prepared processor, including on open rollback.
type Audition struct{ Path, Hash string }

type keepForm struct {
	dest   string
	credit assetcredit.Credit
	top    int
	saving bool
}
type keepResult struct {
	form  *keepForm
	dest  string
	saved library.Entry
	err   error
}

func (p panel) beginKeep() tea.Cmd {
	c := p.chooser
	f := &keepForm{}
	c.keep = f
	c.status = ""
	dir, path := p.amp.Dir, p.amp.Audition.Path
	return func() tea.Msg {
		dest, err := toneplan.KeepDestination(dir, path)
		return keepResult{form: f, dest: dest, err: err}
	}
}

func (p panel) finishKeep(r keepResult) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c == nil || c.keep == nil || c.keep != r.form {
		return p, nil
	}
	if r.err != nil {
		c.keep = nil
		c.status = cleanLabel(r.err.Error())
		return p, nil
	}
	if !r.form.saving {
		c.keep.dest = r.dest
		c.editing, c.text = "Author", ""
		return p, nil
	}
	c.keep = nil
	p.amp.Audition = Audition{}
	c.selectSaved(r.saved)
	return p, nil
}

func (c *chooser) selectSaved(e library.Entry) {
	c.tab = 0
	item := newSearchableNAM(e.Path, e.Hash)
	c.entries = slices.DeleteFunc(c.entries, func(i searchableNAM) bool { return i.choice.path == e.Path })
	c.entries = append(c.entries, item)
	if c.info == nil {
		c.info = make(map[namChoice]library.Entry)
	}
	c.info[item.choice] = e
	c.query, c.folder, c.status = "", "", "Saved · playback unchanged"
	c.selected = item.choice
	c.filter()
	c.list.reset(c.visible)
}

func (p panel) keepKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := p.chooser
	f := c.keep
	if f.saving || f.dest == "" {
		return p, nil
	}
	key := msg.Keystroke()
	if key != "enter" {
		if c.editing != "" {
			c.text = c.input.edit(c.text, msg, 4096)
			c.status = ""
		} else if key == "e" {
			c.editing, c.text, c.status = "Author", f.credit.Author, ""
		} else {
			f.scroll(key, p.contentWidth(), p.height)
		}
		return p, nil
	}
	if msg.IsRepeat || !p.muted {
		return p, nil
	}
	switch c.editing {
	case "Author":
		if assetcredit.Clean(c.text) == "" {
			c.status = "Enter valid author (1–96)"
			return p, nil
		}
		f.credit.Author = c.text
		c.editing, c.text = "Source", f.credit.Source
	case "Source":
		if !assetcredit.PublicPage(c.text) {
			c.status = "Public TONE3000 tone URL required"
			return p, nil
		}
		f.credit.Source = c.text
		c.editing, c.text = "Terms", f.credit.License
	case "Terms":
		if assetcredit.Clean(c.text) == "" {
			c.status = "Enter valid terms (1–96)"
			return p, nil
		}
		f.credit.License = c.text
		c.editing, c.text, f.top = "", "", 0
	default:
		p.refreshRecording()
		if p.take.Busy() {
			c.status = "Stop recording and wait for save"
			return p, nil
		}
		f.saving = true
		parent := p.scanCtx
		if parent == nil {
			parent = context.Background()
		}
		ctx, cancel := context.WithCancel(parent)
		c.cancel = cancel
		var cfg config.Config
		cfg.ModelDir, cfg.Audio = p.amp.Dir, p.amp.Audio
		src, dest, credit := p.amp.Audition, f.dest, toneplan.Credit(f.credit)
		return p, func() tea.Msg {
			defer cancel()
			e, err := toneplan.KeepNAM(ctx, cfg, src.Path, dest, src.Hash, credit, "")
			return keepResult{form: f, saved: e, err: err}
		}
	}
	c.status = ""
	return p, nil
}

func (f *keepForm) scroll(key string, w, h int) []string {
	rows := strings.Split(ansi.Hardwrap("Save to "+strconv.Quote(f.dest)+"\nAuthor "+f.credit.Author+"\nSource "+f.credit.Source+"\nTerms "+f.credit.License, w, true), "\n")
	n := h - 5
	f.top = scrollTop(key, min(f.top, max(0, len(rows)-n)), n, max(0, len(rows)-n))
	return rows[f.top:min(len(rows), f.top+n)]
}
func (c *chooser) keepLines(w, h int) []string {
	f := c.keep
	lines := []string{"Keep in My Tones · Muted"}
	if f.saving || f.dest == "" {
		return append(lines, "Working…  Esc Cancel")
	}
	if c.editing != "" {
		lines = append(lines, "To "+cleanLabel(filepath.Base(f.dest)), c.editing, c.input.view(c.text, w))
		if c.editing == "Source" {
			lines = append(lines, "https://tone3000.com/tones/<id>")
		}
		return append(lines, c.status, "Enter Next  Esc Cancel")
	}
	lines = append(lines, f.scroll("", w, h)...)
	return append(lines, c.status, "↑↓ Review  e Edit  Esc Cancel", "Enter Confirm and save")
}
