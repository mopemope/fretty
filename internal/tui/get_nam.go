package tui

import (
	"context"
	"fmt"
	"strconv"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/tone3000"
)

var preferences = [...]string{"Clean", "Crunch", "High Gain"}

func (c *chooser) closeGet() {
	if v := c.get; v != nil && v.cancel != nil {
		v.cancel()
	}
	c.get = nil
}

func (p panel) getKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := p.chooser
	key := msg.Keystroke()
	if key == "esc" || key == "m" {
		c.closeGet()
		return p, nil
	}
	if msg.IsRepeat {
		return p, nil
	}
	return p.providerKey(c.get, key)
}

func (v *tone3000View) authorize() tea.Cmd {
	if time.Now().Before(v.retry) {
		return nil
	}
	source, pref := v.source, v.preference
	return v.work("Waiting for browser", func(ctx context.Context) tone3000Result {
		if pref != "" {
			flow, detail, err := source.mock.SelectNAM(ctx, pref)
			return tone3000Result{flow: flow, detail: detail, err: err}
		}
		flow, detail, err := source.mock.Open(ctx, source.knownID)
		return tone3000Result{flow: flow, detail: detail, err: err}
	})
}

func (v *tone3000View) reason() string {
	if v.detail.Matches {
		return "Tag match · " + v.preference
	}
	return "Tag " + v.detail.Style + " · official order"
}

func (v *tone3000View) reviewPage() *libraryPaths {
	d, m := v.detail, v.page.Models[v.selected]
	return &libraryPaths{heading: "Selected fixture", text: []string{
		"Author " + strconv.Quote(d.Author),
		fmt.Sprintf("Tone #%d %q", d.ID, d.Title),
		fmt.Sprintf("Model #%d %q", m.ID, m.Name),
		"Terms " + strconv.Quote(d.License),
		d.Source, "NAM A1 · Amp+Cab", v.reason(),
	}}
}

func (v *tone3000View) getLines(w, h int) []string {
	title := "Get NAM · Muted · Fixture"
	if v.confirm {
		lines := v.review.lines(title, w, h)
		lines[len(lines)-1] = "↑↓ Review  y Download & Add  n Back"
		return lines
	}
	status := cleanLabel(v.status)
	if time.Now().Before(v.retry) {
		status = (&tone3000.RateLimitError{Until: v.retry}).Error()
	}
	if v.active != nil {
		return []string{title, v.active.action, "Esc Cancel"}
	}
	if v.flow == nil {
		return []string{title, status, "Enter Select again  Esc Back"}
	}
	d := v.detail
	lines := []string{title, "NAM A1 · Amp+Cab · " + v.preference, v.reason(), cleanLabel(d.Title), "By " + d.Author + " · " + d.License}
	if v.page.Number == 0 {
		return append(lines, status, "Enter Models  Esc Back")
	}
	for i, m := range v.page.Models {
		mark := "  "
		if i == v.selected {
			mark = "› "
		}
		lines = append(lines, fmt.Sprintf("%s#%d %s", mark, m.ID, cleanLabel(m.Name)))
	}
	if len(v.page.Models) == 0 {
		status = "No supported models"
	} else if status == "" {
		status = fmt.Sprintf("Page %d/%d · ←→ Page", v.page.Number, v.page.Total)
	}
	return append(lines, status, "↑↓ Pick  Enter Review  Esc Back")
}
