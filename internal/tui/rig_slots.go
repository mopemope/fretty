package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/mopemope/fretty/internal/library"
)

const (
	rigSlotsKey   = "f11"
	recallRigSlot = "Recall"
)

type rigSlotMenu struct {
	candidate      library.Entry
	candidateLabel string
	status         [library.RigSlotCount]library.RigSlotStatus
	names          [library.RigSlotCount]string
	index          int
	confirm        string
	hint           string
}

func (p panel) canOpenRigSlots() bool {
	return !p.take.Busy() && p.hasRigSlots()
}

func (p panel) hasRigSlots() bool {
	b := p.browser
	return b != nil && p.comparison == nil && !p.tuning() && !p.help && !p.menuOpen &&
		!p.small() && !p.blurred && !b.busy && !b.switching && b.session.Return == nil &&
		b.exitAction == "" && b.helpSearch == nil && b.showList() && (b.visible || p.page == 0)
}

// Cache labels on entry, not on every meter tick. Always resolve again on recall.
func (p *panel) setPlayView(on bool) {
	p.playView = on
	p.cacheNextRig()
	if p.browser == nil {
		return
	}
	s := p.browser.session
	s.PlayView = on
	if !on || s.Offline {
		return
	}
	for i := range p.slotLabels {
		e, status := s.ResolveRigSlot(i)
		p.slotLabels[i] = string(status)
		if status == library.RigSlotReady {
			p.slotLabels[i] = cleanLabel(e.Name)
		}
	}
}

func (p panel) playSlots(w int) string {
	if p.browser == nil || p.browser.session.Offline || !p.canOpenRigSlots() {
		return ""
	}
	var labels []string
	for i, name := range p.slotLabels {
		labels = append(labels, fmt.Sprintf("F%d %s", i+2, ansi.Truncate(name, (w-4)/library.RigSlotCount-3, "…")))
	}
	return strings.Join(labels, "  ")
}

func (p panel) quickRig(index int) (tea.Model, tea.Cmd) {
	if p.take.Busy() && p.browser != nil {
		p.saveNotice = recordingBlocked
		return p, nil
	}
	if !p.canOpenRigSlots() || !p.browser.inactive() || p.browser.session.Offline {
		return p, nil
	}
	target, status := p.browser.session.ResolveRigSlot(index)
	if status != library.RigSlotReady {
		p.saveNotice = fmt.Sprintf("Rig %d %s · Library F11", index+1, status)
		return p, nil
	}
	// Share the admission and rhythm policy with MIDI Program Change.
	return p.guardKeyboardRigRecall(target, func(p panel) (tea.Model, tea.Cmd) { return p.applyRig(&target) })
}

func (p *panel) openRigSlots() {
	b := p.browser
	menu := &rigSlotMenu{}
	if b.visible {
		e := b.entry()
		if e.Kind == "rig" && e.Hash != "" {
			menu.candidate = e
			menu.candidateLabel = b.rigSlotLabel(e)
		}
	}
	for i := range menu.status {
		entry, status := b.session.ResolveRigSlot(i)
		menu.status[i] = status
		if entry.Path != "" {
			menu.names[i] = b.rigSlotLabel(entry)
		}
	}
	p.rigSlots = menu
}

func (b *browser) rigSlotLabel(e library.Entry) string {
	path := b.session.RelativePath(e.Path)
	for _, other := range b.session.Entries {
		if other.Kind == "rig" && other.Name == e.Name && other.Path != e.Path &&
			b.session.RelativePath(other.Path) == path {
			path = e.Path
			break
		}
	}
	return strconv.Quote(e.Name) + " / " + strconv.Quote(path)
}

func (p panel) rigSlotKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	menu, b := p.rigSlots, p.browser
	key := msg.Keystroke()
	if key == "m" {
		p.mute(true)
		return p, nil
	}
	if msg.IsRepeat {
		return p, nil
	}
	if menu.confirm != "" {
		switch key {
		case "esc", "n":
			menu.confirm = ""
		case "y":
			p.saveRigSlot(menu.confirm == "Clear")
		}
		return p, nil
	}
	switch key {
	case "esc", rigSlotsKey:
		p.rigSlots = nil
	case "1", "2", "3":
		menu.index, menu.hint = int(key[0]-'1'), ""
	case "up":
		menu.index, menu.hint = max(0, menu.index-1), ""
	case "down":
		menu.index, menu.hint = min(library.RigSlotCount-1, menu.index+1), ""
	case "delete":
		if b.visible && menu.status[menu.index] != library.RigSlotEmpty {
			menu.confirm = "Clear"
		}
	case "enter":
		if !b.visible {
			return p.recallSlot()
		}
		if menu.candidate.Path == "" {
			menu.hint = "Select a Rig in Library to assign"
		} else if menu.status[menu.index] == library.RigSlotEmpty {
			p.saveRigSlot(false)
		} else {
			menu.confirm = "Replace"
		}
	case "r":
		if b.session.Offline {
			return p.recallSlot()
		}
	}
	return p, nil
}

func (p *panel) saveRigSlot(clear bool) {
	menu, b := p.rigSlots, p.browser
	if clear {
		b.session.ClearRigSlot(menu.index)
	} else if err := b.session.AssignRigSlot(menu.index, menu.candidate); err != nil {
		menu.confirm, menu.hint = "", err.Error()
		return
	}
	p.rigSlots = nil
	b.saveSelection("")
	if b.prompt == "" {
		action := "Assigned"
		if clear {
			action = "Cleared"
		}
		b.status = fmt.Sprintf("%s Rig slot %d", action, menu.index+1)
	}
}

func (p panel) recallSlot() (tea.Model, tea.Cmd) {
	b, menu := p.browser, p.rigSlots
	target, status := b.session.ResolveRigSlot(menu.index)
	if status != library.RigSlotReady {
		menu.hint = "F5 Scan in Library, then reassign"
		if status == library.RigSlotEmpty {
			menu.hint = "Assign a Rig in Library with F11"
		}
		return p, nil
	}
	p.rigSlots = nil
	return p.guardKeyboardRigRecall(target, func(p panel) (tea.Model, tea.Cmd) {
		if p.clicking && !p.browser.session.Offline {
			return p.applyRig(&target)
		}
		p.mute(true)
		return p.prepareTarget(recallRigSlot, &target)
	})
}

func (p panel) guardKeyboardRigRecall(target library.Entry, resume func(panel) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	if !p.browser.visible && p.ampUnsaved() {
		if p.clicking {
			p.saveNotice = "Unsaved Rig · Save or mute before recall"
			return p, nil
		}
		return p.askEdits("Recall "+cleanLabel(target.Name), resume)
	}
	return resume(p)
}

func (p panel) rigSlotLines(state string) []string {
	menu, b := p.rigSlots, p.browser
	if b.session.Offline {
		state = "Offline"
	}
	title := "Rig slots"
	if menu.candidate.Path != "" {
		title = "Assign to 1–3"
	}
	lines := []string{p.warningTitle(title+"  "+state, p.contentWidth())}
	for i, status := range menu.status {
		cursor := " "
		if i == menu.index {
			cursor = "›"
		}
		name := menu.names[i]
		label := string(status)
		if status == library.RigSlotReady {
			label = name
		} else if name != "" {
			label += " " + name
		}
		lines = append(lines, fmt.Sprintf("%s %d  %s", cursor, i+1, label))
	}
	if menu.candidate.Path != "" && menu.confirm != "Clear" {
		lines = append(lines, "Rig "+menu.candidateLabel)
	}
	if menu.confirm != "" {
		return append(lines, fmt.Sprintf("%s slot %d?", menu.confirm, menu.index+1), "y Confirm  n / Esc Back  m Mute")
	}
	lines = append(lines, "1–3 / ↑↓ Pick  Esc Back  m Mute")
	if !b.visible && p.clicking {
		lines = append(lines, "Enter Live recall · keep rhythm")
	} else if !b.visible {
		lines = append(lines, "Enter Recall and mute")
	} else {
		lines = append(lines, "Enter Assign  Delete Clear")
		if b.session.Offline {
			lines = append(lines, "r Recall to draft")
		}
	}
	if menu.hint != "" {
		lines = append(lines, menu.hint)
	}
	return lines
}
