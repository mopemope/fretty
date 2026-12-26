package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty/internal/config"
	"github.com/mopemope/fretty/internal/dsp"
	"github.com/mopemope/fretty/internal/library"
)

type ampSaved struct {
	saved config.Preset
	edit  dsp.Edit
	owner *chooser
	file  string
	err   error
}

func (p panel) hasSavedRig() bool {
	return p.demoSource != "" || p.rig != nil && p.rigSource.RigPath != "" && p.rigSource.RigHash != ""
}

func (p panel) canSaveRig() bool {
	if p.demoTick != nil {
		return p.canNavigate() && !p.menuOpen && len(p.demoBlocks()) > 0
	}
	return p.canEditAmp() && (p.rig != nil || len(p.amp.Blocks) > 0)
}

func (p panel) rigDestination() string {
	if p.demoTick != nil {
		return p.hint("Demo session only · o Tones")
	}
	if p.amp == nil && p.browser != nil {
		return p.browser.session.Dir
	}
	if p.amp != nil && p.amp.RigDir != "" {
		return p.amp.RigDir
	}
	return "."
}

func (p panel) saveRigLines(w int, state string) []string {
	c := p.chooser
	var model, cab string
	if p.demoTick != nil {
		model, cab = p.demoAmpLabel(), p.demoCab
	} else if p.rig != nil {
		model = p.rigSource.Name
	} else {
		model, cab = filepath.Base(p.amp.ModelFile), p.amp.CabFile
	}
	if cab != "" {
		model += " → " + filepath.Base(cab)
	}
	k := p.knobs()
	title := "Save Rig"
	if c.overwrite {
		title = "Overwrite Rig?"
	} else if p.hasSavedRig() {
		title = "Save Rig As"
	}
	if c.afterSave != nil {
		if c.afterSave.action == quitAction {
			title += " → Quit"
		} else {
			title += " → Load"
		}
	}
	lines := []string{accent.Render(title) + "  " + state}
	if len(c.changes) > 0 {
		page, _ := p.changePage(w, "")
		spare := p.changeRoom() - len(page)
		if w >= 54 && spare >= 6 && p.hasKnobs() {
			lines = append(lines, p.signalRack(w, 6)...)
		} else if spare > 0 {
			lines = append(lines, cleanLabel(model))
		}
		lines = append(lines, page...)
		lines = append(lines, section("DESTINATION", w))
	} else if w >= 54 && p.height >= 19 && p.hasKnobs() {
		lines = append(lines, p.signalRack(w, 6)...)
		p.knob = 0
		p.stageMix = stageMixFocus{}
		if p.height >= 23 {
			lines = append(lines, p.stageMixLines(w, p.height-19)...)
		}
		lines = append(lines, p.knobStrip(w, true)...)
		lines = append(lines, fmt.Sprintf("INPUT %+d dB   OUTPUT %+d dB", p.input, p.output), section("DESTINATION", w))
	} else {
		lines = append(lines, cleanLabel(model),
			fmt.Sprintf("IN %+d  OUT %+d  GATE %s", p.input, p.output, k.value(0)),
			fmt.Sprintf("BASS %+d  MIDDLE %+d  TREBLE %+d", k.db[1], k.db[2], k.db[3]))
		if stages := p.stageSummary(); stages != "" {
			lines = append(lines, stages)
		}
	}
	if c.overwrite {
		name, dir := p.demoSource, "Demo session only"
		if p.rig != nil {
			name, dir = filepath.Base(p.rigSource.RigPath), filepath.Dir(p.rigSource.RigPath)
		}
		lines = append(lines, strong.Render(cleanLabel(name)), cleanLabel(dir))
		if c.loading {
			return append(lines, "Saving…")
		}
		if c.status != "" {
			lines = append(lines, cleanLabel(c.status))
		}
		return append(lines, "y Overwrite  a Save As  Esc Cancel")
	}
	dest, label := p.rigDestination(), "Name (.json or .toml)"
	if dest == "." {
		dest = "Current directory (.)"
	}
	if p.demoTick != nil {
		label = "Rig name"
	}
	lines = append(lines, "To: "+cleanLabel(dest), accent.Render(label), c.input.view(c.text, w))
	if c.loading {
		return append(lines, "Saving…")
	}
	hint := "New file only · default .json"
	if p.demoTick != nil {
		hint = "Temporary · no files written"
	} else if p.controls.Bypassed() {
		hint = "Global bypass is temporary"
	}
	if c.status != "" {
		hint = cleanLabel(c.status)
	}
	return append(lines, hint, "Enter Save  Esc Cancel")
}

func (p *panel) openAmpSave(overwrite bool) {
	p.muteFor("Save")
	p.chooser = &chooser{saveRig: true, overwrite: overwrite, changes: p.saveChanges()}
	if !overwrite {
		p.chooser.editing = "Name"
	}
}

func (p panel) saveRigKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c.loading {
		return p, nil
	}
	key := msg.Keystroke()
	if len(c.changes) > 0 && (key == "up" || key == "down" || key == "pgup" || key == "pgdown") {
		_, c.changeTop = p.changePage(p.contentWidth(), key)
		return p, nil
	}
	if key == "esc" {
		p.cancelChooser()
		return p, nil
	}
	if c.overwrite {
		if key == "a" {
			c.overwrite, c.editing, c.status = false, "Name", ""
			return p, nil
		}
		if key != "y" || msg.IsRepeat {
			return p, nil
		}
	} else if key != "enter" {
		c.status = ""
		c.text = c.input.edit(c.text, msg, 255)
		return p, nil
	}
	if msg.IsRepeat {
		return p, nil
	}
	p.refreshRecording()
	if !p.muted || p.take.Busy() {
		c.status = "Stop recording and wait for save"
		return p, nil
	}
	file, name := filepath.Base(p.rigSource.RigPath), p.rigSource.Name
	if !c.overwrite {
		file = strings.TrimSpace(c.text)
		ext := strings.ToLower(filepath.Ext(file))
		if ext != ".json" && ext != ".toml" {
			file += ".json"
		}
		name = strings.TrimSuffix(file, filepath.Ext(file))
		if strings.TrimSpace(name) == "" || !filepath.IsLocal(file) || filepath.Base(file) != file || len(file) > 255 {
			c.status = "Enter a name without a path"
			return p, nil
		}
	}
	if p.demoTick != nil {
		if c.overwrite {
			name = p.demoSource
		}
		p.saveDemo(name, c.overwrite)
		if p.chooser == nil {
			return p.resumeAfterSave(c.afterSave)
		}
		return p, nil
	}
	preset := p.ampSnapshot()
	edit := p.controls.Settings()
	preset.Name = name
	dir, overwrite := p.rigDestination(), c.overwrite
	if dir == "" && !overwrite {
		c.status = "Set rig_dir or model_dir (F2 Paths)"
		return p, nil
	}
	c.loading, c.editing = true, ""
	return p, func() tea.Msg {
		saved, err := library.SaveAmpRig(dir, file, preset, overwrite)
		return ampSaved{owner: c, file: file, saved: saved, edit: edit, err: err}
	}
}

func (p panel) finishAmpSave(msg ampSaved) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c == nil || c != msg.owner || !c.loading {
		return p, nil
	}
	if msg.err != nil {
		c.loading, c.status = false, "Save failed · "+msg.err.Error()
		c.changes = p.saveChanges()
		if !c.overwrite {
			c.editing = "Name"
		}
		if errors.Is(msg.err, os.ErrExist) {
			c.status = "File exists · choose a new name"
		}
		return p, nil
	}
	if p.rig != nil {
		p.rigSource, p.rig = msg.saved, msg.saved.Rig
		p.name = cleanLabel(msg.saved.Name) + " / RIG"
		if p.browser != nil {
			p.browser.original = msg.saved
		}
	}
	// A momentary MIDI control can be released while the write is in
	// flight. Only the snapshot submitted to the worker was saved.
	p.chainChanged = false
	p.baseline = &ampBaseline{
		input: msg.saved.InputDB, output: msg.saved.OutputDB, memory: msg.saved.GainMemory,
		edit: msg.edit, rig: msg.saved.Rig,
	}
	p.saveNotice = "Saved " + cleanLabel(msg.file)
	if c.overwrite {
		p.saveNotice += " · Updated"
	} else {
		p.saveNotice += " · New Rig"
	}
	p.closeChooser()
	if p.ampUnsaved() {
		p.successNotice("Rig saved · newer edits unsaved")
		return p, nil
	}
	p.successNotice(p.saveNotice)
	return p.resumeAfterSave(c.afterSave)
}

func (p panel) ampSnapshot() config.Preset {
	if p.rig != nil {
		return p.snapshotRig(p.rigSource)
	}
	return p.snapshotRig(config.Preset{Name: filepath.Base(p.amp.ModelFile), Rig: &dsp.Rig{Blocks: p.amp.Blocks}})
}
