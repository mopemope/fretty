package tui

import (
	"github.com/mopemope/fretty/internal/library"
	"github.com/mopemope/fretty/internal/practice"
)

// Slots are replaced as a whole. History never holds decoded audio, a
// playback plan or the saved revision used to check for conflicting writes.
type practiceEdit struct {
	settings practice.Settings
	sections library.Sections
	frame    int
}

func (m *practicePanel) snapshotEdit() practiceEdit {
	frame := m.frame
	if v := m.player.Status(); v.Speed != 0 {
		frame = v.Frame
	}
	return practiceEdit{m.settings, m.sections, frame}
}

func (m *practicePanel) rememberEdit(key string) {
	m.pushEdit(key, m.snapshotEdit())
}

func (m *practicePanel) pushEdit(key string, before practiceEdit) {
	// Treat a held tempo or volume key as a single edit.
	if m.heldEdit == key {
		return
	}
	const limit = 64
	if len(m.undo) == limit {
		m.undo = m.undo[1:]
	}
	m.undo, m.redo, m.heldEdit = append(m.undo, before), nil, key
}

func (p *panel) restorePractice(key string) {
	m := p.practice
	from, to := &m.undo, &m.redo
	empty, hint := "Nothing to undo", "Undo · Ctrl+Y Redo"
	if key == "ctrl+y" {
		from, to = to, from
		empty, hint = "Nothing to redo", "Redo · Ctrl+Z Undo"
	}
	if len(*from) == 0 {
		m.hint = empty
		return
	}
	// A recalled section may raise the backing level. Never resume playback.
	p.muteFor("Practice")
	*to = append(*to, m.snapshotEdit())
	last := len(*from) - 1
	v := (*from)[last]
	*from = (*from)[:last]
	m.settings, m.sections, m.frame, m.hint = v.settings, v.sections, v.frame, hint
}
