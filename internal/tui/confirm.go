package tui

import (
	"fmt"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
)

// The continuation receives the current panel, never a snapshot of its
// transport, focus or recording state. Only an explicit discard or a
// successful save can run it.
type editPrompt struct {
	practice, relink bool
	action           string
	label            func(int) string
	source           *chooser
	resume           func(panel) (tea.Model, tea.Cmd)
}

const quitAction = "Quit"

func (p panel) askEdits(action string, resume func(panel) (tea.Model, tea.Cmd)) (panel, tea.Cmd) {
	p.muteFor("Confirm")
	p.confirm = &editPrompt{action: action, resume: resume}
	return p, nil
}

func (p panel) requestQuit(force bool) (tea.Model, tea.Cmd) {
	if force {
		return p.quitAmp()
	}
	if b := p.browser; b != nil && b.unbackedDraft() {
		p.muteFor("Confirm")
		b.notice = "Unsaved draft · Keep or Revert first"
		return p, nil
	}
	if b := p.browser; b.previewHasAmpEdits() {
		// The current controls belong to the candidate. Saving here
		// would write the wrong sound.
		p.muteFor("Confirm")
		b.notice = "Unsaved Amp · Keep or Revert first"
		return p, nil
	}
	if p.chooser != nil && p.chooser.loading && (p.practiceUnsaved() || p.ampUnsaved()) {
		// A pending capture must not finish behind the question.
		p.cancelChooser()
	}
	return p.guardPractice(quitAction, panel.quitAfterPractice)
}

func (p panel) quitAfterPractice() (tea.Model, tea.Cmd) {
	p.closePractice()
	if p.ampUnsaved() {
		return p.askEdits(quitAction, panel.quitAmp)
	}
	return p.quitAmp()
}

func (p panel) guardPractice(action string, resume func(panel) (tea.Model, tea.Cmd)) (tea.Model, tea.Cmd) {
	if !p.practiceUnsaved() {
		return resume(p)
	}
	p.muteFor("Confirm")
	p.practice.hint = ""
	p.confirm = &editPrompt{action: action, practice: true, resume: resume}
	return p, nil
}

func (p panel) quitAmp() (tea.Model, tea.Cmd) {
	p.mute(true)
	p.closeChooser()
	p.quitting = true
	return p, tea.Quit
}

func (p panel) confirmKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.Keystroke()
	if key == "ctrl+c" {
		return p.quitAmp()
	}
	if key == "m" {
		p.muteFor("Manual")
	}
	if msg.IsRepeat || p.blurred || p.small() {
		return p, nil
	}
	ask := p.confirm
	if ask.practice {
		switch {
		case key == "esc" || key == "n" && ask.relink:
			p.practice.hint = ""
			p.confirm = nil
			return p, nil
		case key == "s" && !ask.relink && p.practice.needsRelink():
			ask.relink = true
			return p, nil
		case key == "s" && !ask.relink || key == "y" && ask.relink:
			ask.relink = false
			if !p.savePractice() {
				return p, nil
			}
		case key != "d" || ask.relink:
			return p, nil
		}
		p.confirm = nil
		return ask.resume(p)
	}
	switch key {
	case "esc":
		p.confirm = nil
	case "d":
		p.confirm = nil
		return ask.resume(p)
	case "s":
		p.refreshRecording()
		if p.take.Busy() || (p.demoTick != nil && ask.action == quitAction) {
			return p, nil
		}
		// Retain the exact selection, including a manually entered path.
		ask.source = p.chooser
		p.closeChooser()
		p.confirm = nil
		p.openAmpSave(p.browser == nil && p.hasSavedRig())
		p.chooser.afterSave = ask
	}
	return p, nil
}

func (p panel) resumeAfterSave(ask *editPrompt) (tea.Model, tea.Cmd) {
	if ask == nil {
		return p, nil
	}
	p.chooser = ask.source
	return ask.resume(p)
}

func (p panel) confirmLines(w int, state string) []string {
	action := p.confirm.action
	if p.confirm.practice {
		m := p.practice
		lines := []string{accent.Render("Unsaved Practice") + "  " + state, strong.Render(action + "?"), m.name}
		if m.song != nil {
			lines = append(lines, "Song · "+cleanLabel(m.song.Name))
		}
		if p.confirm.relink {
			return append(lines, "Replace song WAV link?", "y Replace and save   n / Esc Cancel")
		}
		if m.hint != "" {
			lines = append(lines, m.hint)
		}
		return append(lines, "s Save and continue", "d Discard edits  Esc Cancel")
	}
	if label := p.confirm.label; label != nil {
		action = "Load " + label(w-len("Load ?"))
	}
	lines := []string{accent.Render("Unsaved changes") + "  " + state, strong.Render(action + "?"), section("CHANGED", w)}
	b := p.baseline
	changed := p.changedControls()
	var changes []string
	if changed.input {
		changes = append(changes, fmt.Sprintf("Input %+d → %+d dB", b.input, p.input))
	}
	if changed.output {
		changes = append(changes, fmt.Sprintf("Output %+d → %+d dB", b.output, p.output))
	}
	if changed.memory {
		changes = append(changes, "Gain A/B")
	}
	if changed.pitch {
		changes = append(changes, fmt.Sprintf("Pitch %+d → %+d st", b.edit.Pitch.Semitones, p.controls.Settings().Pitch.Semitones))
	}
	if changed.fx {
		changes = append(changes, "FX")
	}
	if changed.knobs {
		changes = append(changes, "Gate / EQ")
	}
	if changed.stages {
		label := "Stages"
		if p.demoTick == nil && !p.chainChanged {
			var diff saveChanges
			v := p.controls.Settings()
			for i, block := range v.Blocks {
				diff.stage(i+1, b.edit.Blocks[i], block)
			}
			if len(diff) > 0 {
				// Save rows separate the field name and values with two spaces.
				label, _, _ = strings.Cut(diff[0], "  ")
				if len(diff) > 1 {
					label += fmt.Sprintf(" +%d", len(diff)-1)
				}
			}
		}
		changes = append(changes, label)
	}
	lines = append(lines, packKeys(w, changes...)...)
	lines = append(lines, section("OPTIONS", w))
	switch {
	case p.demoTick != nil && action == quitAction:
		lines = append(lines, "Demo saves end with this session")
	case p.take.Busy():
		lines = append(lines, "Waiting for recording to finish")
	case p.browser != nil:
		lines = append(lines, "s Save Amp As then continue")
	case action == quitAction:
		lines = append(lines, "s Save then quit")
	default:
		lines = append(lines, "s Save then continue")
	}
	return append(lines, "d Discard edits  Esc Cancel")
}

func (p panel) loadCapture(path, hash string) (tea.Model, tea.Cmd) {
	c := p.chooser
	full := c.stage == "" && !c.cab
	last := path == "" && len(p.switchBlocks()) == 1
	if c.removeAt == 0 && (full || last) && p.ampUnsaved() {
		action := "Switch to dry"
		if path != "" {
			action = "Load " + cleanLabel(filepath.Base(path))
		}
		m, cmd := p.askEdits(action, func(p panel) (tea.Model, tea.Cmd) { return p.prepareCapture(path, hash) })
		if path != "" {
			name := cleanLabel(filepath.Base(path))
			rank := toneRank{}
			prefix, suffix := "", ""
			if hash != "" {
				choice := namChoice{path, hash}
				rank = c.rank[choice]
				prefix, name, suffix = c.toneParts(choice)
				suffix = " · " + suffix
			} else if i := c.dl.downloadRow; i >= 0 && i < len(c.dl.downloads) && c.dl.downloads[i].Path == path {
				rank = c.dl.rank(i)
			}
			m.confirm.label = func(w int) string { return rankedLabel(prefix, name, suffix, rank, w) }
		}
		return m, cmd
	}
	return p.prepareCapture(path, hash)
}
