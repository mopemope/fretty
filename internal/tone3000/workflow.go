package tone3000

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/mopemope/fretty.go/internal/assetcredit"
)

// Mock uses a caller-owned loopback fixture. The opener models an explicit
// browser action and never defaults to a process launcher.
type Mock struct {
	origin, clientID string
	open             browserOpener
}

func NewMock(origin, clientID string, open func(context.Context, string) error) (*Mock, error) {
	if !localOrigin(origin) || clientID == "" || open == nil {
		return nil, errOrigin
	}
	return &Mock{origin: origin, clientID: clientID, open: open}, nil
}

func (Mock) Format(w fmt.State, _ rune) { io.WriteString(w, "[TONE3000 mock]") }

// Workflow is scoped to one user authorization. Its owner serializes
// operations and abandons the workflow on cancellation.
type Workflow struct{ view *toneView }

func (Workflow) Format(w fmt.State, _ rune) { io.WriteString(w, "[TONE3000 workflow]") }

type Summary struct {
	Gear, Style                          string
	Matches                              bool
	ID                                   int64
	Title, Author, License, Source, Kind string
	Replacement                          bool
}

type Model struct {
	ID   int64
	Name string
}

type Page struct {
	Number, Total int
	Models        []Model
}

func (m *Mock) Open(ctx context.Context, knownTone int64) (*Workflow, Summary, error) {
	return m.openTone(ctx, toneRequest{toneID: knownTone, architecture: "1"}, "")
}

// SelectNAM simulates one browser selection. The preference stays local.
// No catalog endpoint, automatic model choice or unfiltered A2 fallback.
func (m *Mock) SelectNAM(ctx context.Context, preference string) (*Workflow, Summary, error) {
	switch preference {
	case "Clean", "Crunch", "High Gain":
	default:
		return nil, Summary{}, errRequest
	}
	return m.openTone(ctx, toneRequest{ampCab: true, architecture: "1"}, preference)
}

func (m *Mock) openTone(ctx context.Context, request toneRequest, preference string) (*Workflow, Summary, error) {
	session, err := selectTone(ctx, m.origin, m.clientID, request, m.open)
	if err != nil {
		return nil, Summary{}, err
	}
	view, err := session.details(ctx)
	if err != nil {
		return nil, Summary{}, err
	}
	t := view.detail
	d := Summary{ID: t.ID, Title: t.Title, Author: t.User.Username, License: t.License, Source: t.URL, Kind: t.Format, Replacement: view.pendingReplacement, Gear: t.Gear, Style: "Unknown"}
	if request.ampCab {
		cr := assetcredit.Credit{Author: d.Author, License: d.License, Source: d.Source}
		if !cr.Valid() || d.Kind != "nam" || d.Gear != "amp-cab" && d.Gear != "full-rig" {
			return nil, Summary{}, errResponse
		}
		// Official tags, format and gear belong to the Tone, not individual
		// models. Every row of this single Tone ties, preserving provider order.
		for _, tag := range t.Tags {
			if tag.ID <= 0 {
				continue
			}
			name := strings.ToLower(strings.TrimSpace(tag.Name))
			if name == "high-gain" {
				name = "high gain"
			}
			switch name {
			case "clean", "crunch", "high gain":
				if strings.EqualFold(name, preference) {
					d.Style = preference
					d.Matches = true
				} else if d.Style == "Unknown" {
					d.Style = name
				}
			}
		}
	}
	return &Workflow{view}, d, nil
}

func (w *Workflow) ApproveTone(id int64) error { return w.view.confirmReplacement(id) }

// PageFor requests exactly one page. The integrated test flow restricts
// NAM to A1. File decoding still decides whether a particular model works.
func (w *Workflow) PageFor(ctx context.Context, page int) (Page, error) {
	v := w.view
	architecture := ""
	if v.detail.Format == "nam" {
		architecture = "1"
	}
	if err := v.loadPage(ctx, page, architecture); err != nil {
		return Page{}, err
	}
	result := Page{Number: v.page.Page, Total: v.page.Pages, Models: make([]Model, 0, len(v.page.Data))}
	for _, model := range v.page.Data {
		result.Models = append(result.Models, Model{model.ID, model.Name})
	}
	return result, nil
}

func (w *Workflow) Choose(id int64) error { return w.view.choose(id) }

type Artifact struct {
	ToneID, ModelID                             int64
	Name, Kind, Author, Source, License, SHA256 string
	Data                                        []byte
}

func (Artifact) Format(w fmt.State, _ rune) { io.WriteString(w, "[verified TONE3000 fixture]") }

// Download requires a separate explicit confirmation and an independent
// file SHA256 supplied by the test harness. It publishes no files.
func (w *Workflow) Download(ctx context.Context, id int64, expected string) (Artifact, error) {
	d, err := w.view.downloadChosen(ctx, id, expected)
	if err != nil {
		return Artifact{}, err
	}
	t := d.source
	return Artifact{
		ToneID: t.ID, ModelID: d.modelID, Name: d.name, Kind: t.Format, Author: t.User.Username,
		Source: t.URL, License: t.License, SHA256: d.sha256, Data: d.data,
	}, nil
}
