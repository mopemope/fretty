package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mopemope/fretty.go/internal/library"
	"github.com/mopemope/fretty.go/internal/tone3000"
)

// Only the test harness supplies a fixture source. Release entry points
// have no credentials, opener, expected digest, or asset staging function.
type tone3000Fixture struct {
	mock    *tone3000.Mock
	knownID int64
	pin     func(toneID, modelID int64) string
	stage   func(context.Context, tone3000.Artifact) (library.Entry, error)
}

type tone3000View struct {
	cancel   context.CancelFunc
	source   *tone3000Fixture
	flow     *tone3000.Workflow
	detail   tone3000.Summary
	page     tone3000.Page
	selected int
	confirm  bool
	active   *tone3000Request
	artifact *tone3000.Artifact
	status   string
	retry    time.Time
}

type tone3000Request struct{ action string }

type tone3000Result struct {
	request  *tone3000Request
	flow     *tone3000.Workflow
	detail   tone3000.Summary
	page     tone3000.Page
	artifact *tone3000.Artifact
	entry    library.Entry
	err      error
}

func (v *tone3000View) work(action string, f func(context.Context) tone3000Result) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	req := &tone3000Request{action}
	v.active, v.cancel, v.status = req, cancel, ""
	return func() tea.Msg {
		result := f(ctx)
		result.request = req
		return result
	}
}

func (b *browser) closeTone3000() {
	if v := b.tone3000; v != nil {
		if v.cancel != nil {
			v.cancel()
		}
		b.tone3000 = nil
	}
}

func (p panel) tone3000Key(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	b, key := p.browser, msg.Keystroke()
	v := b.tone3000
	if msg.IsRepeat {
		return p, nil
	}
	switch key {
	case "esc":
		b.closeTone3000()
		return p, nil
	case "q":
		b.closeTone3000()
		return p.leaveLibrary(true)
	}
	if v.active != nil || v.source == nil || time.Now().Before(v.retry) {
		return p, nil
	}
	if v.artifact != nil {
		if key != "enter" {
			return p, nil
		}
		asset, stage := *v.artifact, v.source.stage
		return p, v.work("Prepare local fixture", func(ctx context.Context) tone3000Result {
			entry, err := stage(ctx, asset)
			entry.Name, entry.Kind, entry.Hash = asset.Name, asset.Kind, asset.SHA256
			entry.Author, entry.Source, entry.License = asset.Author, asset.Source, asset.License
			return tone3000Result{entry: entry, err: err}
		})
	}
	if v.flow == nil {
		if key != "enter" {
			return p, nil
		}
		if !b.session.Offline {
			p.mute(true)
		}
		source := v.source
		return p, v.work("Waiting for browser", func(ctx context.Context) tone3000Result {
			flow, detail, err := source.mock.Open(ctx, source.knownID)
			return tone3000Result{flow: flow, detail: detail, err: err}
		})
	}
	if v.detail.Replacement {
		if key == "y" {
			if err := v.flow.ApproveTone(v.detail.ID); err != nil {
				v.status = err.Error()
			} else {
				v.detail.Replacement = false
			}
		}
		return p, nil
	}
	if v.confirm {
		if key == "n" {
			v.confirm = false
		}
		if key != "y" {
			return p, nil
		}
		id := v.page.Models[v.selected].ID
		flow, digest := v.flow, v.source.pin(v.detail.ID, id)
		v.confirm, v.selected = false, -1
		return p, v.work("Fetching selected fixture", func(ctx context.Context) tone3000Result {
			artifact, err := flow.Download(ctx, id, digest)
			return tone3000Result{artifact: &artifact, err: err}
		})
	}
	switch key {
	case "enter":
		if v.page.Number == 0 {
			return p, v.loadPage(1)
		}
		if v.selected < 0 {
			return p, nil
		}
		if err := v.flow.Choose(v.page.Models[v.selected].ID); err != nil {
			v.status = err.Error()
		} else {
			v.confirm = true
		}
	case "left":
		if v.page.Number > 1 {
			return p, v.loadPage(v.page.Number - 1)
		}
	case "right":
		if v.page.Number > 0 && v.page.Number < v.page.Total {
			return p, v.loadPage(v.page.Number + 1)
		}
	case "up", "down":
		if len(v.page.Models) > 0 {
			if v.selected < 0 {
				v.selected = 0
			} else {
				v.selected = scrollTop(key, v.selected, 1, len(v.page.Models)-1)
			}
		}
	}
	return p, nil
}

func (v *tone3000View) loadPage(number int) tea.Cmd {
	v.page, v.selected = tone3000.Page{}, -1
	flow := v.flow
	return v.work("Loading model page", func(ctx context.Context) tone3000Result {
		page, err := flow.PageFor(ctx, number)
		return tone3000Result{page: page, err: err}
	})
}

func (p panel) finishTone3000(msg tone3000Result) (tea.Model, tea.Cmd) {
	b := p.browser
	if b == nil || b.tone3000 == nil || b.tone3000.active != msg.request {
		return p, nil
	}
	v := b.tone3000
	v.cancel()
	v.active, v.cancel = nil, nil
	if msg.err != nil {
		var rate *tone3000.RateLimitError
		if errors.As(msg.err, &rate) {
			v.retry, b.tone3000Retry = rate.Until, rate.Until
		}
		v.status = msg.err.Error()
		return p, nil
	}
	switch {
	case msg.flow != nil:
		v.flow, v.detail = msg.flow, msg.detail
	case msg.page.Number != 0:
		v.page = msg.page
	case msg.artifact != nil:
		v.artifact = msg.artifact
	case msg.entry.Path != "":
		b.openPack(p.currentPreset())
		b.pack.setFixture(msg.entry)
		b.closeTone3000()
	}
	return p, nil
}

func (v *tone3000View) lines() []string {
	const title = "TONE3000 • Public tones"
	const back = "Esc Back"
	if v.source == nil {
		return []string{title, "Integration unavailable", "https://www.tone3000.com/", back}
	}
	titleMock := "TONE3000 • Loopback fixture"
	status := cleanLabel(v.status)
	if time.Now().Before(v.retry) {
		status = (&tone3000.RateLimitError{Until: v.retry}).Error()
	}
	if v.active != nil {
		status = v.active.action
	}
	if v.flow == nil {
		return []string{titleMock, "Muted • Authorize fixture browser", status, "Enter Browse  Esc Back"}
	}
	d := v.detail
	lines := []string{titleMock, cleanLabel(d.Title),
		cleanLabel(d.Author) + " • " + cleanLabel(d.License), cleanLabel(d.Source)}
	switch {
	case v.active != nil:
		return append(lines, status, back)
	case v.artifact != nil:
		return append(lines, cleanLabel(v.artifact.Name), "Verified fixture • SHA256 matched", status, "Enter Stage candidate  Esc Back")
	case v.detail.Replacement:
		return append(lines, "Replacement Tone "+fmt.Sprint(d.ID), "y Approve  Esc Cancel")
	case v.confirm:
		return append(lines, "Fetch "+cleanLabel(v.page.Models[v.selected].Name)+"?", "y Fetch this model  n Cancel", back)
	case v.page.Number == 0:
		kind := strings.ToUpper(d.Kind)
		if d.Kind == "nam" {
			kind += " A1"
		}
		return append(lines, status, "Enter Models • "+kind, back)
	}
	lines = append(lines, fmt.Sprintf("Page %d/%d", v.page.Number, max(1, v.page.Total)))
	for i, m := range v.page.Models {
		marker := "  "
		if v.selected == i {
			marker = "> "
		}
		lines = append(lines, marker+cleanLabel(m.Name))
	}
	if len(v.page.Models) == 0 {
		lines = append(lines, "No supported models")
	}
	return append(lines, status, "↑↓ Pick  ←→ Page  Enter  Esc")
}
