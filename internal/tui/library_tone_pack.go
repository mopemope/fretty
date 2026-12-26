package tui

import (
	"errors"
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode"

	tea "charm.land/bubbletea/v2"

	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

type tonePackView struct {
	list                         rows[namChoice]
	matches                      []int // indexes in the immutable folder snapshot
	input                        fieldInput
	query, text                  string
	editing                      bool
	fixture                      *library.Entry
	packs                        []library.TonePack
	base                         config.Preset
	candidate                    *config.Preset
	kind                         string
	folder, row, stage           int
	active, restarted            bool
	correction, confirmKind, add bool
	status                       string
}

func (b *browser) openPack(live config.Preset) {
	if b.session.Offline {
		live = b.draft.Preset
	}
	v := &tonePackView{base: live, kind: "nam"}
	draft := b.draft.Preset.Rig.Blocks
	if len(draft) != 0 {
		id := draft[b.draft.Index].ID
		v.stage = max(0, slices.IndexFunc(live.Rig.Blocks, func(b dsp.Block) bool { return b.ID == id }))
		if draft[b.draft.Index].Kind == "ir" {
			v.kind = "ir"
		}
	}
	v.packs = b.session.TonePacks(v.kind)
	v.filter("")
	b.pack = v
}

func (v *tonePackView) filter(query string) {
	v.query = query
	v.matches = v.matches[:0]
	needle := strings.ToLower(query)
	var ids []namChoice
	if len(v.packs) > 0 {
		for i, e := range v.packs[v.folder].Entries {
			if needle == "" || strings.Contains(strings.ToLower(e.Name), needle) || strings.Contains(strings.ToLower(filepath.Base(e.Path)), needle) {
				v.matches = append(v.matches, i)
				ids = append(ids, namChoice{e.Path, e.Hash})
			}
		}
	}
	v.list.reset(ids)
	if len(v.matches) > 0 && !slices.Contains(v.matches, v.row) {
		v.row = v.matches[0]
	}
}

func (v *tonePackView) entry() (e library.Entry) {
	if len(v.matches) > 0 {
		e = v.packs[v.folder].Entries[v.row]
	}
	return e
}

func (v *tonePackView) target() (dsp.Block, bool) {
	if len(v.base.Rig.Blocks) == 0 {
		return dsp.Block{}, false
	}
	return v.base.Rig.Blocks[v.stage], true
}

func (p panel) packKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	b, key := p.browser, shortcut(msg)
	v := b.pack
	if msg.IsRepeat && key != "up" && key != "down" {
		return p, nil
	}
	if b.busy {
		if key == "esc" {
			if b.poll != nil {
				p.mute(true)
			}
			b.interruptSwitch()
		}
		return p, nil
	}
	if v.active {
		switch key {
		case "esc", "n":
			if b.session.Offline {
				v.active, v.candidate, v.status = false, nil, "Draft unchanged"
				return p, nil
			}
			return p.returnPack()
		case "y":
			if v.candidate != nil {
				if !reflect.DeepEqual(b.draft.Preset, *v.candidate) {
					b.draft.Change(*v.candidate)
				}
				b.session.Return, b.session.BeforePreview = nil, nil
				b.status = "Kept stage edit. u Undo / s Save"
				b.pack = nil
			}
		case "u":
			if !b.session.Offline && p.muted && !p.blurred && !p.small() {
				p.mute(false)
			}
		case "q":
			p.mute(true)
			if b.unsaved() || b.previewHasAmpEdits() {
				v.status = "Unsaved edits · resolve preview first"
				return p, nil
			}
			return p.requestQuit(false)
		}
		return p, nil
	}
	if v.confirmKind || v.correction {
		if key == "esc" || key == "n" {
			v.confirmKind, v.correction, v.status = false, false, "Selection canceled"
		} else if v.confirmKind && key == "y" || v.correction && key == "c" {
			return p.tryPack(v.add, true, v.correction)
		}
		return p, nil
	}
	if v.editing {
		switch key {
		case "esc":
			v.editing = false
		case "enter":
			v.filter(v.text)
			v.editing = false
		default:
			v.text = v.input.edit(v.text, msg, library.QueryInputLimit)
		}
		return p, nil
	}
	e := v.entry()
	switch key {
	case "/":
		if !p.muted && !b.session.Offline {
			p.pendingInput = &msg
			return p, nil
		}
		v.editing, v.text = true, v.query
	case "q":
		return p.leaveLibrary(true)
	case "esc":
		b.pack = nil
		b.notice = ""
	case "tab", "shift+tab":
		if v.fixture != nil {
			return p, nil
		}
		if v.kind == "nam" {
			v.kind = "ir"
		} else {
			v.kind = "nam"
		}
		v.packs = b.session.TonePacks(v.kind)
		v.folder, v.row = 0, 0
		v.filter("")
	case "pgup", "pgdown":
		delta := 1
		if key == "pgup" {
			delta = -1
		}
		v.folder = max(0, min(v.folder+delta, len(v.packs)-1))
		v.row = 0
		v.filter("")
	case "up", "down":
		if len(v.matches) > 0 {
			v.row = v.matches[v.list.move(msg, slices.Index(v.matches, v.row), 1)]
		}
	case "j", "l":
		step := 1
		if key == "j" {
			step = -1
		}
		v.stage = max(0, min(v.stage+step, len(v.base.Rig.Blocks)-1))
	case "u":
		if v.restarted && p.muted && !p.blurred && !p.small() {
			p.mute(false)
			v.restarted = false
		}
		return p, nil
	case "a":
		if e.Path != "" {
			b.details = packDetails(b.session.Catalog, e)
			details := b.details
			return p, func() tea.Msg {
				d := library.Draft{Preset: config.Preset{Rig: &dsp.Rig{}}}
				_, err := d.PackCandidate(library.PackEdit{Entry: e, Add: true})
				status := "Compatible at default settings"
				if err != nil {
					status = err.Error()
				}
				return packInfo{details, status}
			}
		}
	case "enter", "+":
		target, exists := v.target()
		if e.Path != "" && (key == "+" || exists) {
			add := key == "+"
			draftIndex := slices.IndexFunc(b.draft.Preset.Rig.Blocks, func(stage dsp.Block) bool { return stage.ID == target.ID })
			differentDraftKind := draftIndex >= 0 && b.draft.Preset.Rig.Blocks[draftIndex].Kind != e.Kind
			if !add && (target.Kind != e.Kind || differentDraftKind) {
				v.confirmKind, v.add = true, add
				v.status = "Replace " + strings.ToUpper(target.Kind) + " with " + strings.ToUpper(e.Kind) + "?"
				if target.Kind == e.Kind {
					v.status = "Draft: replace " + strings.ToUpper(b.draft.Preset.Rig.Blocks[draftIndex].Kind) + " with " + strings.ToUpper(e.Kind) + "?"
				}
				return p, nil
			}
			return p.tryPack(add, false, false)
		}
	default:
		return p, nil
	}
	v.status = ""
	return p, nil
}

func (p panel) returnPack() (tea.Model, tea.Cmd) {
	b := p.browser
	req := b.beginRequest("n", nil)
	req.Action = "Pack return"
	b.request = req
	return p.switchWorker("n", nil, req, p.currentPreset(), nil, "return")
}

func (p panel) tryPack(add, kindChange, withoutCorrection bool) (tea.Model, tea.Cmd) {
	b, v := p.browser, p.browser.pack
	if !b.session.Offline {
		if p.holdsSwitch() {
			v.status = "Release MIDI pedal first"
			return p, nil
		}
		v.base = p.currentPreset()
	}
	entry := v.entry()
	target, _ := v.target()
	edit := library.PackEdit{Entry: entry, StageID: target.ID, Add: add, AllowKindChange: kindChange, WithoutCorrection: withoutCorrection}
	v.add, v.confirmKind, v.correction = add, false, false
	v.status = ""
	base, draft, testOnly := v.base, b.draft, v.fixture != nil
	req := b.beginRequest("v", &entry)
	req.Action = "Pack preview"
	if b.session.Offline {
		req.Action = "Check draft edit"
	}
	b.request = req
	build := func(result *libraryResult) (config.Preset, error) {
		next, err := (library.Draft{Preset: base}).PackCandidate(edit)
		if err != nil {
			return config.Preset{}, err
		}
		result.packDraftVersion = draft.Preset.Rig
		hasStage := slices.ContainsFunc(draft.Preset.Rig.Blocks, func(b dsp.Block) bool { return b.ID == edit.StageID })
		if !testOnly && (hasStage || (edit.StageID == "" && len(draft.Preset.Rig.Blocks) == 0)) {
			keep, err := draft.PackCandidate(edit)
			if err != nil {
				return config.Preset{}, fmt.Errorf("Draft: %w", err)
			}
			result.packDraft = &keep
		}
		return next, nil
	}
	return p.switchWorker("v", nil, req, base, build, "preview")
}

func (p panel) finishPackPreparation(msg libraryResult) bool {
	b, v := p.browser, p.browser.pack
	if v == nil {
		return true
	}
	if msg.packAction != "return" && (b.interrupted || p.blurred || p.small()) {
		b.interrupted = false
		v.status = "Switch canceled"
		return true
	}
	if msg.err != nil {
		var correction *library.PackCorrectionError
		v.correction = errors.As(msg.err, &correction)
		v.status = msg.err.Error()
		return true
	}
	if msg.packAction == "preview" {
		if msg.packDraftVersion != b.draft.Preset.Rig {
			v.status = "Draft changed. Select the stage again"
			return true
		}
		if b.session.Offline {
			v.active, v.candidate = true, msg.packDraft
			return true
		}
	}
	return false
}

func (b *browser) completePack(msg libraryResult, restart bool) {
	v := b.pack
	returning := msg.packAction == "return"
	v.active, v.restarted, v.candidate = !returning, restart, msg.packDraft
	v.status = ""
	if returning {
		v.status = "Original Rig restored"
	}
	if restart {
		b.session.PackRestart = &library.PackRestart{
			Draft: b.draft, Saved: b.savedPreset, Base: v.base, Candidate: v.candidate, Fixture: v.fixture,
			Kind: v.kind, Folder: v.folder, Row: v.row, Stage: v.stage, Active: v.active, Returning: returning,
		}
	}
}

func (p *panel) resumePack() {
	b := p.browser
	s := b.session
	h := s.PackRestart
	if h == nil {
		return
	}
	s.PackRestart = nil
	p.page, p.block, p.field, p.band = h.Page, h.Block, h.Field, h.Band
	b.visible, b.draft, b.savedPreset = true, h.Draft, h.Saved
	b.pack = &tonePackView{
		base: h.Base, candidate: h.Candidate, kind: h.Kind, packs: s.TonePacks(h.Kind),
		folder: h.Folder, row: h.Row, stage: h.Stage, active: h.Active, restarted: true,
	}
	b.pack.filter("")
	if h.Fixture != nil {
		b.pack.setFixture(*h.Fixture)
	}
	if h.Returning {
		b.pack.status = "Original Rig restored"
	}
	if h.Failed {
		b.pack.status = "Preview restart failed • Original Rig restored"
	}
}

func (p panel) packLines() []string {
	b, v := p.browser, p.browser.pack
	// The outgoing panel may render one last frame before tea.Quit.
	// Only resumePack can confirm the replacement actually opened.
	if p.quitting && b.session.Next != nil {
		return []string{"Folder Variants", "Muted · Switching"}
	}
	state := "Selected file · / Search"
	footer := "+ Add  Esc Back"
	move := "Tab Kind  PgUp/Dn Folder  j/l Stage"
	target, exists := v.target()
	stage := "Target: add first stage"
	if exists {
		name := target.ID
		if asset := filepath.Base(target.File); asset != "." && asset != "" {
			name += " / " + asset
		}
		stage = fmt.Sprintf("Target %d %s", v.stage+1, cleanLabel(name))
		if v.add && (v.active || b.switching) {
			stage = fmt.Sprintf("Add in section of %d %s", v.stage+1, cleanLabel(name))
		}
	}
	if v.fixture != nil {
		move = "j/l Stage • a Fixture details"
	}
	if exists {
		switch {
		case b.session.Offline:
			footer = "Enter Replace stage in draft  + Add"
			state = "Selected · / Search  Esc Back"
		case p.muted:
			footer = "Enter Load muted  + Add  Esc Back"
		default:
			footer = "Enter Try live  + Add  Esc Back"
		}
	}
	folder, file, author := "Folder: none configured", "No candidates", ""
	if len(v.packs) > 0 {
		pack := v.packs[v.folder]
		folder = fmt.Sprintf("Folder %d/%d %s", v.folder+1, len(v.packs), cleanLabel(pack.Folder))
		if pack.Skipped > 0 {
			file = fmt.Sprintf("%d excluded", pack.Skipped)
		}
		if e := v.entry(); e.Path != "" {
			file = fmt.Sprintf("%d/%d %s", v.row+1, len(pack.Entries), cleanLabel(e.Name))
			if pack.Skipped > 0 {
				file += fmt.Sprintf(" +%d excluded", pack.Skipped)
			}
			author = "a Details • " + cleanLabel(e.Author)
		}
	}
	status := cleanLabel(v.status)
	if status == "" && !b.session.Offline {
		status = "Levels may differ • Check cabinet"
	}
	if v.active {
		state, move, footer = "Audition Live", "m Mute", "y Keep  Esc / n Revert"
		if p.muted {
			state, move = "Audition Muted", "u Unmute  m Mute"
			if v.restarted {
				state = "Muted restart • Audition"
			}
		}
		if b.session.Offline {
			state, move, footer = "Offline • Edit ready", "", "y Keep  Esc / n Cancel"
		}
		if v.candidate == nil {
			status = "Draft has no matching target stage"
			if v.fixture != nil {
				status = "TONE3000 fixture • Preview only"
			}
			footer = "Keep unavailable • Esc / n Revert"
		}
		if p.rig != nil && !b.session.Offline && (config.Preset{Rig: p.rig}).DoubleCab() {
			status = "Warning: double cabinet"
		}
	} else if v.restarted {
		state = "Muted restart"
		move = "u Unmute  " + move
	}
	if b.switching {
		state, move, footer = b.request.Action+" preparing", "m Mute", "Esc Cancel"
		if b.poll != nil {
			state = b.pending.request.Action + " Switching"
		}
	}
	if v.confirmKind {
		state, footer = "Confirm stage kind change", "y Confirm  Esc / n Cancel"
	}
	if v.correction {
		state, move, footer = "Correction cannot be kept", "Remove normalize & calibration", "c Try without  Esc / n Cancel"
	}
	if !b.session.Offline && p.muted && !strings.Contains(state, "Muted") {
		state = "Muted • " + state
	}
	heading := "Folder Variants"
	if v.fixture != nil {
		heading = "TONE3000 fixture"
	}
	format := "NAM Capture"
	if v.kind == "ir" {
		format = "WAV IR"
	}
	lines := []string{heading + " • " + format, stage, state, folder}
	if v.editing {
		return append(lines, "Search / "+v.input.view(v.text, p.contentWidth()-9), "Enter Search  Esc Back")
	}
	if len(v.matches) > 0 && !v.active && !b.switching && !v.confirmKind && !v.correction {
		cursor := slices.Index(v.matches, v.row)
		n := min(len(v.matches), p.height-8)
		width := p.contentWidth()
		lw := width
		if width >= minPaneWidth {
			lw = (width - 3) / 2
		}
		labels := v.list.lines(cursor, lw, n, func(id namChoice, _ int) string {
			if id.path == v.entry().Path {
				return file
			}
			return cleanLabel(filepath.Base(id.path))
		})
		if lw != width {
			e := v.entry()
			details := []string{"Selected", cleanLabel(filepath.Base(e.Path)), "Role " + assetRole(e), "Author " + known(e.Author), "Source " + known(e.Source), "Terms " + known(e.License)}
			if extra := min(len(details), p.height-8) - len(labels); extra > 0 {
				labels = append(labels, make([]string, extra)...)
			}
			labels = joinPanes(labels, details, lw, width-lw-3)
		}
		lines = append(lines, labels...)

	} else {
		if v.query != "" && len(v.matches) == 0 {
			file = "No matches · / Search"
		}
		lines = append(lines, file)
	}
	return append(lines, author, strings.TrimSpace(status), move, footer)
}

type packInfo struct {
	details *entryDetails
	status  string
}

func packDetails(c *library.Catalog, e library.Entry) *entryDetails {
	d := newEntryDetails(c, e)
	d.pages[0].fields = append([]detailField{
		{"Selected file", filepath.Base(e.Path)}, {"Parent folder", filepath.Dir(c.RelativePath(e.Path))},
		{"Compatibility", "Checking file"}, {"Inference size", "Default for a different NAM"},
	}, d.pages[0].fields...)
	d.pages[0].heading = "F6 " + e.Kind + " " + strconv.Quote(e.Name)
	return d
}

func cleanLabel(s string) string {
	return strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return '�'
		}
		return r
	}, s)
}

func (v *tonePackView) setFixture(entry library.Entry) {
	v.kind = entry.Kind
	v.packs = []library.TonePack{{Folder: "TONE3000 test fixture", Entries: []library.Entry{entry}}}
	v.fixture = &entry
	v.filter("")
}
