package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/mopemope/fretty.go/internal/config"
	"github.com/mopemope/fretty.go/internal/dsp"
	"github.com/mopemope/fretty.go/internal/library"
)

type ampSaved struct {
	owner *chooser
	file  string
	err   error
}

func (p panel) canSaveRig() bool {
	if p.demoNAM {
		return p.canNavigate() && !p.menuOpen
	}
	return p.canChooseCab() && len(p.amp.Blocks) > 0
}

func (p panel) rigDestination() string {
	if p.demoNAM {
		return "Demo session only · o Tones"
	}
	if p.amp.RigDir != "" {
		return p.amp.RigDir
	}
	return "."
}

func (p panel) saveRigLines(w int, state string) []string {
	c := p.chooser
	var model, cab string
	if p.demoNAM {
		model, cab = demoRigs[p.demoIndex].amp+".nam", p.demoCab
	} else {
		model, cab = filepath.Base(p.amp.ModelFile), p.amp.CabFile
	}
	if cab != "" {
		model += " → " + filepath.Base(cab)
	}
	k := p.knobs()
	lines := []string{accent.Render("Save Rig") + "  " + state}
	if w >= 54 && p.height >= 19 && p.hasKnobs() {
		lines = append(lines, p.signalRack(w, 6)...)
		p.knob = 0
		lines = append(lines, p.knobStrip(w, true)...)
		lines = append(lines, fmt.Sprintf("INPUT %+d dB   OUTPUT %+d dB", p.input, p.output), section("SAVE AS", w))
	} else {
		lines = append(lines, cleanLabel(model),
			fmt.Sprintf("IN %+d  OUT %+d  GATE %s", p.input, p.output, k.value(0)),
			fmt.Sprintf("BASS %+d  MIDDLE %+d  TREBLE %+d", k.db[1], k.db[2], k.db[3]))
	}
	dest, label := p.rigDestination(), "Name (.json or .toml)"
	if dest == "." {
		dest = "Current directory (.)"
	}
	if p.demoNAM {
		label = "Rig name"
	}
	lines = append(lines, "To: "+cleanLabel(dest), accent.Render(label), c.input.view(c.text, w))
	if c.loading {
		return append(lines, "Saving…")
	}
	hint := "New file only · default .json"
	if p.demoNAM {
		hint = "Temporary · no files written"
	} else if p.controls.Bypassed() {
		hint = "Saves active chain without bypass"
	}
	if c.status != "" {
		hint = cleanLabel(c.status)
	}
	return append(lines, hint, "Enter Save  Esc Cancel")
}

func (p panel) saveRigKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c.loading {
		return p, nil
	}
	switch msg.Keystroke() {
	case "esc":
		p.closeChooser()
	case "enter":
		if msg.IsRepeat {
			return p, nil
		}
		p.refreshRecording()
		if !p.muted || p.take.Busy() {
			c.status = "Stop recording and wait for save"
			return p, nil
		}
		file := strings.TrimSpace(c.text)
		ext := strings.ToLower(filepath.Ext(file))
		if ext != ".json" && ext != ".toml" {
			file += ".json"
		}
		name := strings.TrimSuffix(file, filepath.Ext(file))
		if strings.TrimSpace(name) == "" || !filepath.IsLocal(file) || filepath.Base(file) != file || len(file) > 255 {
			c.status = "Enter a name without a path"
			return p, nil
		}
		if p.demoNAM {
			for _, d := range p.demoSaved {
				if d.name == name {
					c.status = "Rig already exists"
					return p, nil
				}
			}
			p.demoSaved = append(p.demoSaved, demoSnapshot{
				name: name, index: p.demoIndex, cab: p.demoCab, knobs: p.demoKnobs, input: p.input, output: p.output,
			})
			p.saveNotice = "Saved · o Tones → " + name
			p.closeChooser()
			return p, nil
		}
		preset := p.snapshotRig(config.Preset{Name: name, Rig: &dsp.Rig{Blocks: p.amp.Blocks}})
		dir := p.rigDestination()
		c.loading, c.editing = true, ""
		return p, func() tea.Msg { return ampSaved{c, file, library.SaveAs(dir, file, preset)} }
	default:
		c.status = ""
		c.text = c.input.edit(c.text, msg, 255)
	}
	return p, nil
}

func (p panel) finishAmpSave(msg ampSaved) (tea.Model, tea.Cmd) {
	c := p.chooser
	if c == nil || msg.owner != c {
		// A confirmed write can finish after blur or resize closes the form.
		p.saveNotice = "Saved " + cleanLabel(msg.file)
		if msg.err != nil {
			p.saveNotice = "Save failed · " + cleanLabel(msg.err.Error())
		}
		return p, nil
	}
	if msg.err != nil {
		c.loading, c.editing, c.status = false, "Name", msg.err.Error()
		if errors.Is(msg.err, os.ErrExist) {
			c.status = "File exists · choose a new name"
		}
		return p, nil
	}
	p.saveNotice = "Saved " + cleanLabel(msg.file)
	p.closeChooser()
	return p, nil
}
